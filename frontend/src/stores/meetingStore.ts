import { makeAutoObservable, runInAction } from "mobx"
import { tileKeyForStream, streamFromTrackEvent } from "../webrtc/tileKeys"
import {
  extractPublisherFromStreamId,
  extractPublisherFromTrackId,
  ownerPeerForTrackId,
  resolvePeerDisplayName,
  trackBelongsToPeer,
} from "../webrtc/peerFromTrack"

function buildIceServers(): RTCIceServer[] {
  const stun = (import.meta.env.VITE_STUN_URL as string | undefined)?.trim()
  const turn = (import.meta.env.VITE_TURN_URL as string | undefined)?.trim()
  const turnUser = (import.meta.env.VITE_TURN_USERNAME as string | undefined)?.trim()
  const turnPass = (import.meta.env.VITE_TURN_PASSWORD as string | undefined)?.trim()

  const out: RTCIceServer[] = []

  if (stun) {
    out.push({ urls: stun });
  } else {
    out.push({ urls: "stun:stun.l.google.com:19302" });
  }

  if (turn) {
    out.push({
      urls: turn.split(",").map((x) => x.trim()).filter(Boolean),
      username: turnUser || undefined,
      credential: turnPass || undefined,
    });
  }

  return out
}

const ICE_SERVERS: RTCIceServer[] = buildIceServers()

export type RemoteTile = {
  tileKey: string
  stream: MediaStream
  /** Имя на плитке */
  peerLabel: string
  publisherId: string
}

export type ChatMessage = {
  id: string
  from: string
  text: string
  ts: number
  mine: boolean
}

function wsBaseURL(): string {
  const protocoleType = window.location.protocol === "https:" ? "wss:" : "ws:"
  return `${protocoleType}//${window.location.host}/ws`
}

export class MeetingStore {
  phase: "join" | "meeting" = "join"
  roomId = ""
  displayName = ""
  inRoom = false
  ws: WebSocket | null = null
  pc: RTCPeerConnection | null = null
  localStream: MediaStream | null = null
  micEnabled = true
  camEnabled = true
  remotes: RemoteTile[] = []
  chatMessages: ChatMessage[] = []
  chatDraft = ""
  chatOpen = false
  unreadChatCount = 0
  knownPeers: string[] = []
  statusText = ""
  errorText = ""
  connectionState: RTCPeerConnectionState | "" = ""

  private pendingWebRTC = false
  private roomIdActive = ""
  private displayNameActive = ""
  private publisherTrackSeq = new Map<string, number>()
  private leaveTimers = new Map<string, number>()

  private remoteByTileKey = new Map<string, RemoteTile>()
  private remoteBySigKey = new Map<string, RemoteTile>()

  constructor() {
    makeAutoObservable(this, {}, { autoBind: true })
  }

  setRoomId(id: string) {
    this.roomId = id;
  }

  setDisplayName(name: string) {
    this.displayName = name;
  }

  setChatDraft(newMsg: string) {
    this.chatDraft = newMsg
  }

  toggleChat() {
    this.chatOpen = !this.chatOpen
    if (this.chatOpen) {
      this.unreadChatCount = 0
    }
  }

  private pushChat(msg: ChatMessage) {
    this.chatMessages = [...this.chatMessages, msg].slice(-200)
  }

  private log(msg: string) {
    this.statusText = msg
  }

  private teardownPeer() {
    if (this.pc) {
      try {
        this.pc.close()
      } catch {
        /* ошибка */
      }
      this.pc = null
    }
    runInAction(() => {
      this.remotes.forEach(remote => remote.stream.getTracks().forEach(track => track.stop()))
      this.remotes = []
      this.remoteByTileKey.clear()
      this.remoteBySigKey.clear()
      this.connectionState = ""
      this.publisherTrackSeq.clear()
      this.leaveTimers.forEach((id) => window.clearTimeout(id))
      this.leaveTimers.clear()
    })
  }

  private publisherIdForTrack(trackId: string): string {
    return (
      extractPublisherFromTrackId(trackId) ?? ownerPeerForTrackId(trackId, this.knownPeers) ?? ""
    )
  }

  private publisherIdFromMedia(stream: MediaStream, trackId: string): string {
    const sid = stream.id && String(stream.id).trim()
    return extractPublisherFromStreamId(sid) ?? this.publisherIdForTrack(trackId)
  }

  private labelForTrackId(trackId: string): string {
    return resolvePeerDisplayName(trackId, this.knownPeers)
  }

  private refreshRemotePeerLabels() {
    this.remotes = this.remotes.map((r) => {
      const tid =
        r.stream.getVideoTracks()[0]?.id ?? r.stream.getAudioTracks()[0]?.id ?? ""
      const peerLabel = tid ? this.labelForTrackId(tid) : r.peerLabel
      const publisherId = tid ? this.publisherIdFromMedia(r.stream, tid) : r.publisherId
      const next: RemoteTile = {
        tileKey: r.tileKey,
        stream: r.stream,
        peerLabel: publisherId || peerLabel,
        publisherId: publisherId || r.publisherId,
      }
      this.remoteByTileKey.set(r.tileKey, next)
      return next
    })
  }

  private bumpPublisherSeq(publisherId: string) {
    if (!publisherId) return
    const next = (this.publisherTrackSeq.get(publisherId) ?? 0) + 1;

    this.publisherTrackSeq.set(publisherId, next);

    const timer = this.leaveTimers.get(publisherId);

    if (timer !== undefined) {
      window.clearTimeout(timer);
      this.leaveTimers.delete(publisherId);
    }
  }

  private clearLocalMedia() {
    if (this.localStream) {
      this.localStream.getTracks().forEach((t) => t.stop());
      this.localStream = null;
    }
  }

  leaveMeeting() {
    if (this.ws?.readyState === WebSocket.OPEN && this.roomIdActive && this.displayNameActive) {
      try {
        this.ws.send(
          JSON.stringify({
            type: "leave_room",
            room_id: this.roomIdActive,
            from: this.displayNameActive,
          }),
        )
      } catch {
        /* noop */
      }
    }

    this.teardownPeer();

    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }

    this.clearLocalMedia()

    runInAction(() => {
      this.phase = "join"
      this.inRoom = false
      this.knownPeers = []
      this.chatMessages = []
      this.chatDraft = ""
      this.chatOpen = false
      this.unreadChatCount = 0
      this.errorText = ""
      this.pendingWebRTC = false
    })
  }

  /** Данные для кнопки на входе */
  async enterMeeting() {
    const room = this.roomId.trim();
    const name = this.displayName.trim();
    if (!room || !name) {
      runInAction(() => {
        this.errorText = "Укажите имя и ID комнаты";
      })

      return
    }
    runInAction(() => {
      this.errorText = ""
      this.phase = "meeting"
      this.roomIdActive = room
      this.displayNameActive = name
      this.inRoom = false
      this.pendingWebRTC = true
    })

    this.connectSocket();
  }

  private connectSocket() {
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      this.ws.close();
    }
    const url = wsBaseURL();
    this.log("Подключение…");

    const ws = new WebSocket(url);
    this.ws = ws;

    ws.onopen = () => {
      runInAction(() => this.log("Сигналинг: ок"))

      ws.send(
        JSON.stringify({
          type: "join_room",
          room_id: this.roomIdActive,
          from: this.displayNameActive,
        }),
      )
    }

    ws.onclose = () => {
      runInAction(() => {
        this.log("Отключено")
        this.inRoom = false
        this.knownPeers = []
      })
      this.teardownPeer()
    }

    ws.onerror = () => {
      runInAction(() => {
        this.errorText = "Ошибка WebSocket. Запущен ли бэкенд :8080 и proxy Vite?"
      })
    }

    ws.onmessage = async (e) => {
      await this.handleServerMessage(e.data as string)
    }
  }

  private async handleServerMessage(rawMassage: string) {
    let msg: Record<string, unknown>

    try {
      msg = JSON.parse(rawMassage) as Record<string, unknown>
    } catch {
      return
    }

    const type = msg.type as string

    if (type === "error") {
      runInAction(() => {
        this.errorText = String((msg as { code?: string }).code ?? "error");
      })
      return
    }

    if (type === "joined") {
      const raw = msg.peers
      const peers = Array.isArray(raw)
        ? (raw as unknown[]).map(massage => String(massage).trim()).filter(Boolean)
        : []
      runInAction(() => {
        this.inRoom = true;
        this.errorText = "";
        this.knownPeers = peers.filter(peer => peer !== this.displayNameActive);
      })
      if (this.pendingWebRTC) {
        this.pendingWebRTC = false;

        await this.startWebRTC()
      }
      return
    }

    if (type === "peer_joined" && msg.from) {
      const id = String(msg.from)

      if (id === this.displayNameActive) {
        return;
      }

      runInAction(() => {
        if (!this.knownPeers.includes(id)) {
          this.knownPeers = [...this.knownPeers, id];
        }

        this.refreshRemotePeerLabels()
      })

      return
    }

    if (type === "peer_left" && msg.from) {
      const from = String(msg.from)

      const peersForOwner = this.knownPeers.includes(from)
        ? this.knownPeers
        : [...this.knownPeers, from];

      const seqAtLeave = this.publisherTrackSeq.get(from) ?? 0;
      const oldTimer = this.leaveTimers.get(from);

      if (oldTimer !== undefined) {
        window.clearTimeout(oldTimer);
      }
      const timer = window.setTimeout(() => {
        runInAction(() => {
          const currentSeq = this.publisherTrackSeq.get(from) ?? 0;

          // Костыль для переподключения (если после peer_left пришел новый track того же участника, то его не удаляю)
          // Надо подумать как сделать иначе!!!!
          if (currentSeq != seqAtLeave) {
            return;
          }

          const keep: RemoteTile[] = []

          this.remotes.forEach(remote => {
            const byPublisher = remote.publisherId === from;
            const byTracks = remote.stream.getTracks().some(track => trackBelongsToPeer(track.id, from, peersForOwner));

            if (byPublisher || byTracks) {
              remote.stream.getTracks().forEach(track => track.stop());
              this.remoteByTileKey.delete(remote.tileKey);
            }

            keep.push(remote);
          });

          this.remotes = keep;
          this.knownPeers = this.knownPeers.filter(peer => peer !== from);
          this.refreshRemotePeerLabels();
          this.leaveTimers.delete(from);
        })
      }, 1200)
      this.leaveTimers.set(from, timer);

      return
    }

    if (type === "chat_message") {
      const from = String(msg.from ?? "");
      const payload = (msg.payload ?? {}) as { text?: unknown };
      const text = typeof payload.text === "string" ? payload.text.trim() : "";

      if (!from || !text) {
        return;
      }

      const mine = from === this.displayNameActive;

      runInAction(() => {
        this.pushChat({
          id: `${Date.now()}-${Math.random()}`,
          from,
          text,
          ts: Date.now(),
          mine,
        })

        if (!mine && !this.chatOpen) {
          this.unreadChatCount += 1;
        }
      })

      return
    }

    if (type === "webrtc_answer" && this.pc) {
      this.log("Ответ SFU");

      await this.pc.setRemoteDescription(msg.payload as RTCSessionDescriptionInit);

      if (this.ws?.readyState === WebSocket.OPEN) {
        this.ws.send(
          JSON.stringify({
            type: "webrtc_answer_applied",
            room_id: this.roomIdActive,
            from: this.displayNameActive,
          }),
        )
      }

      return
    }

    if (type === "webrtc_renegotiate_offer" && this.pc) {
      await this.handleRenegotiateOffer(msg.payload as RTCSessionDescriptionInit);

      return
    }

    if (type === "webrtc_ice" && this.pc && msg.payload) {
      try {
        await this.pc.addIceCandidate(msg.payload as RTCIceCandidateInit);
      } catch {
        /* noop */
      }
      return
    }
  }

  private async handleRenegotiateOffer(payload: RTCSessionDescriptionInit) {
    if (!this.pc || !this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return;
    }

    try {
      await this.pc.setRemoteDescription(payload);
      const ans = await this.pc.createAnswer();
      await this.pc.setLocalDescription(ans);

      this.ws.send(
        JSON.stringify({
          type: "webrtc_renegotiate_answer",
          room_id: this.roomIdActive,
          from: this.displayNameActive,
          payload: { type: ans.type, sdp: ans.sdp },
        }),
      )
    } catch (e) {
      runInAction(() => {
        this.errorText = e instanceof Error ? e.message : "renegotiate failed";
      })
    }
  }

  private async startWebRTC() {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return

    this.teardownPeer()
    this.clearLocalMedia()

    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        // Аудиотрек поднимаем всегда, чтобы после переподключения микрофон можно было
        // гарантированно включать/выключать через track.enabled. Пока так
        video: true,
        audio: true,
      });

      stream.getAudioTracks().forEach(track => (track.enabled = this.micEnabled));
      stream.getVideoTracks().forEach(track => (track.enabled = this.camEnabled));

      runInAction(() => {
        this.localStream = stream;
      })
    } catch (err) {
      runInAction(() => {
        this.errorText = err instanceof Error ? err.message : "Нет доступа к камере/микрофону"
      })

      return
    }

    const pc = new RTCPeerConnection({
      iceServers: ICE_SERVERS,
    });

    runInAction(() => {
      this.pc = pc;
    })

    pc.onconnectionstatechange = () => {
      runInAction(() => {
        this.connectionState = pc.connectionState;

        // Костыльно вызываем teardownPeer против замирания картинки после непредвиденного выхода
        if (pc.connectionState === "failed") {
          this.errorText = "Проблема соединения. При необходимости переподключитесь"
        }
      })
    }

    pc.ontrack = event => {
      const stream = streamFromTrackEvent(event);
      const tk = tileKeyForStream(stream);
      const rawSid = stream.id && String(stream.id).trim();

      runInAction(() => {
        let tile = this.remoteByTileKey.get(tk);

        if (!tile) {
          const peerLabel = this.labelForTrackId(event.track.id);
          const publisherId = this.publisherIdFromMedia(stream, event.track.id);
          this.bumpPublisherSeq(publisherId);

          tile = {
            tileKey: tk,
            stream,
            peerLabel: publisherId || peerLabel,
            publisherId,
          };

          this.remoteByTileKey.set(tk, tile);
          this.remotes = [...this.remotes, tile];

          if (rawSid) {
            this.remoteBySigKey.set(rawSid, tile);
          }
        } else {
          const peerLabel = this.labelForTrackId(event.track.id);
          const publisherId = this.publisherIdFromMedia(stream, event.track.id);
          this.bumpPublisherSeq(publisherId || tile.publisherId);

          const next: RemoteTile = {
            tileKey: tk,
            stream,
            peerLabel: publisherId || peerLabel,
            publisherId: publisherId || tile.publisherId,
          };

          this.remoteByTileKey.set(tk, next);
          this.remotes = this.remotes.map(remote => (remote.tileKey === tk ? next : remote));

          if (rawSid) {
            this.remoteBySigKey.set(rawSid, next);
          }
        }

        event.track.onended = () => {
          const alive = stream.getTracks().filter((t) => t.readyState !== "ended");

          if (alive.length === 0) {
            runInAction(() => {
              const t2 = this.remoteByTileKey.get(tk);

              if (t2) {
                this.remoteByTileKey.delete(tk)
                if (rawSid) this.remoteBySigKey.delete(rawSid)
                this.remotes = this.remotes.filter((r) => r.tileKey !== tk)
              }
            });
          }
        }
      })
    }

    this.localStream!.getTracks().forEach(track => pc.addTrack(track, this.localStream!))

    pc.onicecandidate = (e) => {
      if (!e.candidate || !this.ws || this.ws.readyState !== WebSocket.OPEN) {
        return;
      }

      this.ws.send(
        JSON.stringify({
          type: "webrtc_ice",
          room_id: this.roomIdActive,
          from: this.displayNameActive,
          payload: e.candidate.toJSON(),
        }),
      )
    }

    try {
      const offer = await pc.createOffer();
      await pc.setLocalDescription(offer);

      this.ws.send(
        JSON.stringify({
          type: "webrtc_offer",
          room_id: this.roomIdActive,
          from: this.displayNameActive,
          payload: { type: offer.type, sdp: offer.sdp },
        }),
      )

      this.log("Отправлен offer")
    } catch (e) {
      runInAction(() => {
        this.errorText = e instanceof Error ? e.message : "createOffer failed"
      })
    }
  }

  async toggleMic() {
    this.micEnabled = !this.micEnabled;
    this.localStream?.getAudioTracks().forEach(track => (track.enabled = this.micEnabled));
  }

  async toggleCam() {
    this.camEnabled = !this.camEnabled;
    this.localStream?.getVideoTracks().forEach(track => (track.enabled = this.camEnabled));
  }

  sendChat() {
    const text = this.chatDraft.trim();

    if (!text || !this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return;
    }

    const out = {
      type: "chat_message",
      room_id: this.roomIdActive,
      from: this.displayNameActive,
      payload: { text },
    }
    this.ws.send(JSON.stringify(out))

    this.pushChat({
      id: `${Date.now()}-${Math.random()}`,
      from: this.displayNameActive,
      text,
      ts: Date.now(),
      mine: true,
    })

    this.chatDraft = "";
  }

}

export const meetingStore = new MeetingStore()
