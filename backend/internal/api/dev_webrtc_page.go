package api

import (
	"fmt"
	"net/http"
)

func registerDevWebRTCPage(mux *http.ServeMux) {
	mux.HandleFunc("/dev/webrtc-test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, devWebRTCHTML)
	})
}

const devWebRTCHTML = `<!DOCTYPE html>
<html lang="ru">
<head>
    <meta charset="utf-8">
    <title>WebRTC SFU Debug</title>
    <style>
        body { font-family: sans-serif; max-width: 900px; margin: 20px auto; background: #f9f9f9; padding: 0 15px; }
        #log { height: 250px; overflow-y: auto; background: #1a1a1a; color: #aaa; padding: 10px; font-size: 12px; border-radius: 5px; margin-top: 15px; white-space: pre-wrap; }
        video { width: 260px; background: #000; border-radius: 6px; margin: 0 10px 10px 0; }
        .controls { background: #fff; padding: 15px; border: 1px solid #ddd; border-radius: 6px; margin-bottom: 20px; }
        input { margin-right: 10px; padding: 4px; border: 1px solid #ccc; }
        button { padding: 5px 12px; cursor: pointer; margin-right: 5px; }
    </style>
</head>
<body>
    <h2>SFU Debug Console</h2>
    <div class="controls">
        <label>Room:</label> <input id="room" value="test-room">
        <label>From:</label> <input id="from" value="user-a">
        <div style="margin-top:10px">
            <button id="conn">1. Connect</button>
            <button id="join">2. Join Room</button>
            <button id="rtc">3. Start WebRTC</button>
            <button id="stop" style="color:red">Close</button>
        </div>
    </div>

    <div id="video_box">
        <video id="local" autoplay playsinline muted></video>
        <div id="remotes" style="display:inline"></div>
    </div>
    <div id="log"></div>

<script>
    let ws, pc, localStream;
    let _s_seq = 0;
    const _s_map = new WeakMap();

    const log = (...args) => {
        const e = document.getElementById('log');
        e.textContent += args.map(a => typeof a === 'object' ? JSON.stringify(a) : a).join(' ') + '\n';
        e.scrollTop = e.scrollHeight;
    };

    const getKeys = () => ({
        room_id: document.getElementById('room').value,
        from: document.getElementById('from').value
    });

    document.getElementById('conn').onclick = () => {
        if (ws) ws.close();
        const url = (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws';
        ws = new WebSocket(url);
        ws.onopen = () => log("WebSocket Open:", url);
        ws.onclose = (e) => { log("WS Closed", e.code); cleanRTC(); };
        
        ws.onmessage = async (ev) => {
            const m = JSON.parse(ev.data);
            const { room_id, from } = getKeys();

            if (m.type === 'webrtc_answer' && pc) {
                log("<< webrtc_answer");
                await pc.setRemoteDescription(m.payload);
                ws.send(JSON.stringify({ type: 'webrtc_answer_applied', room_id, from }));
                log(">> webrtc_answer_applied");
            } 
            else if (m.type === 'webrtc_renegotiate_offer' && pc) {
                log("<< webrtc_renegotiate_offer");
                await pc.setRemoteDescription(m.payload);
                const ans = await pc.createAnswer();
                await pc.setLocalDescription(ans);
                ws.send(JSON.stringify({
                    type: 'webrtc_renegotiate_answer',
                    room_id, from,
                    payload: { type: ans.type, sdp: ans.sdp }
                }));
                log(">> webrtc_renegotiate_answer");
            }
            else if (m.type === 'webrtc_ice' && pc && m.payload) {
                pc.addIceCandidate(m.payload).catch(e => log("ICE err", e));
            }
            else if (m.type === 'peer_left') {
                log("Peer left:", m.from);

                document.querySelectorAll('.remote-tile').forEach(el => {
                    const v = el.querySelector('video');
                    if (v && v.srcObject) {
                        v.srcObject.getTracks().forEach(t => {
                            if (t.id && t.id.startsWith(m.from + '-')) el.remove();
                        });
                    }
                });

                const sig = (m.room_id || room_id) + '-' + m.from;
                const el = document.querySelector('[data-sig="'+sig+'"]');
                if (el) el.remove();
            } else {
                log("Msg:", m);
            }
        };
    };

    function cleanRTC() {
        if (pc) { try { pc.close(); } catch(e){} pc = null; }
        document.getElementById('remotes').innerHTML = '';
        log("RTC Cleared");
    }

    document.getElementById('stop').onclick = () => { if(ws) ws.close(); cleanRTC(); };

    document.getElementById('join').onclick = () => {
        if (!ws) return log("No WS!");
        const req = { type: 'join_room', ...getKeys() };
        ws.send(JSON.stringify(req));
        log(">> join_room", req.room_id);
    };

    document.getElementById('rtc').onclick = async () => {
        if (!ws || ws.readyState !== 1) return log("WS not ready");
        cleanRTC();

        localStream = await navigator.mediaDevices.getUserMedia({ video: true, audio: true });
        document.getElementById('local').srcObject = localStream;

        pc = new RTCPeerConnection({ iceServers: [{ urls: 'stun:stun.l.google.com:19302' }] });
        localStream.getTracks().forEach(t => pc.addTrack(t, localStream));

        pc.ontrack = (ev) => {
            const stream = (ev.streams && ev.streams[0]) ? ev.streams[0] : new MediaStream([ev.track]);
            
            // Костыль для Firefox
            let tk = _s_map.get(stream);
            if (!tk) {
                const sid = stream.id && stream.id.trim();
                tk = sid || ('gen-' + (++_s_seq));
                _s_map.set(stream, tk);
            }

            if (document.querySelector('[data-tk="'+tk+'"]')) return;

            const wrap = document.createElement('div');
            wrap.className = 'remote-tile';
            wrap.style.display = 'inline-block';
            wrap.dataset.tk = tk;
            if (stream.id) wrap.dataset.sig = stream.id;

            const v = document.createElement('video');
            v.autoplay = true; v.playsInline = true;
            v.srcObject = stream;
            wrap.appendChild(v);
            document.getElementById('remotes').appendChild(wrap);

            ev.track.onended = () => {
                if (stream.getTracks().every(t => t.readyState === 'ended')) wrap.remove();
            };
        };

        pc.onicecandidate = (e) => {
            if (e.candidate) {
                const { room_id, from } = getKeys();
                ws.send(JSON.stringify({ type: 'webrtc_ice', room_id, from, payload: e.candidate }));
            }
        };

        const offer = await pc.createOffer();
        await pc.setLocalDescription(offer);
        const { room_id, from } = getKeys();
        ws.send(JSON.stringify({
            type: 'webrtc_offer', room_id, from,
            payload: { type: offer.type, sdp: offer.sdp }
        }));
        log(">> webrtc_offer");
    };
</script>
</body>
</html>`
