package sfu

import (
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/intervalpli"
	"github.com/pion/webrtc/v4"
	"go.uber.org/zap"
)

const rtpReadBuf = 1500

// SignalingSender отправляет JSON в сокет
type SignalingSender interface {
	SendRTC(data []byte) bool
}

type RoomPeer struct {
	ConnID string
	Send   SignalingSender
}

type RoomPeerSource interface {
	RTCPeers(roomID, skipID string) []RoomPeer
}

type Gateway struct {
	log    *zap.Logger
	peers  RoomPeerSource
	api    *webrtc.API
	iceCfg []webrtc.ICEServer

	mu      sync.Mutex
	sess    map[string]*session
	pendICE map[string][]webrtc.ICECandidateInit
	tracks  map[string][]*pubTrack // pubConnID -> треки
}

type session struct {
	pc       *webrtc.PeerConnection
	send     SignalingSender
	roomID   string
	connID   string
	clientID string

	renegMu     sync.Mutex
	renegActive bool
	renegDirty  bool

	// Нужно ли долить треки после первого ответа
	waitInject bool
	injectDone bool
}

type pubTrack struct {
	roomID    string
	pubConnID string
	pubUID    string
	local     *webrtc.TrackLocalStaticRTP
	subs      map[string]*webrtc.RTPSender // subID -> sender
}

func NewGateway(log *zap.Logger, peers RoomPeerSource, iceCfg []webrtc.ICEServer) *Gateway {
	m := &webrtc.MediaEngine{}
	_ = m.RegisterDefaultCodecs()

	ir := &interceptor.Registry{}
	_ = webrtc.RegisterDefaultInterceptors(m, ir)

	// PLI для нормальной картинки
	pli, _ := intervalpli.NewReceiverInterceptor()
	if pli != nil {
		ir.Add(pli)
	}

	api := webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(ir))

	return &Gateway{
		log:     log,
		peers:   peers,
		api:     api,
		iceCfg:  iceCfg,
		sess:    make(map[string]*session),
		pendICE: make(map[string][]webrtc.ICECandidateInit),
		tracks:  make(map[string][]*pubTrack),
	}
}

func (g *Gateway) iceServers() []webrtc.ICEServer {
	if len(g.iceCfg) > 0 {
		return g.iceCfg
	}
	return []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}}
}

func (g *Gateway) CloseConn(connID string) {
	var jobs []renotify
	g.mu.Lock()

	delete(g.pendICE, connID)

	// Ушел паблишер: чистим его треки у всех
	if list := g.tracks[connID]; len(list) > 0 {
		affected := make(map[string]*session)
		for _, pt := range list {
			for subID, sender := range pt.subs {
				if s, ok := g.sess[subID]; ok && sender != nil {
					_ = s.pc.RemoveTrack(sender)
					affected[subID] = s
				}
			}
		}
		delete(g.tracks, connID)
		for _, s := range affected {
			jobs = append(jobs, renotify{sub: s, send: s.send})
		}
	}

	// Ушел подписчик: вычищаем его из чужих мап
	for _, list := range g.tracks {
		for _, pt := range list {
			delete(pt.subs, connID)
		}
	}

	if s, ok := g.sess[connID]; ok {
		delete(g.sess, connID)
		_ = s.pc.Close()
	}
	g.mu.Unlock()

	for _, j := range jobs {
		g.startRenegotiation(j.sub, j.send)
	}
}

type renotify struct {
	sub  *session
	send SignalingSender
}

func (g *Gateway) HandleOffer(peer SignalingSender, cid, rid, uid string, payload []byte) {
	var off webrtc.SessionDescription
	if err := json.Unmarshal(payload, &off); err != nil || off.SDP == "" {
		return
	}

	g.mu.Lock()
	if old, ok := g.sess[cid]; ok {
		delete(g.sess, cid)
		_ = old.pc.Close()
	}
	g.mu.Unlock()

	pc, err := g.api.NewPeerConnection(webrtc.Configuration{ICEServers: g.iceServers()})
	if err != nil {
		return
	}

	s := &session{
		pc: pc, send: peer, roomID: rid, connID: cid, clientID: uid,
	}

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		b, _ := json.Marshal(map[string]any{
			"type":    "webrtc_ice",
			"payload": c.ToJSON(),
		})
		peer.SendRTC(b)
	})

	pc.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		g.onPublisherTrack(s, tr)
	})

	// "Доливаем" треки тех, кто уже в комнате
	injected := 0
	g.mu.Lock()
	src := g.peers
	g.mu.Unlock()
	if src != nil {
		for _, p := range src.RTCPeers(rid, cid) {
			injected += g.addExistingRoomTracksToPeer(s, p.ConnID)
		}
	}
	s.waitInject = injected > 0

	if err := pc.SetRemoteDescription(off); err != nil {
		_ = pc.Close()
		return
	}

	ans, _ := pc.CreateAnswer(nil)
	_ = pc.SetLocalDescription(ans)

	g.mu.Lock()
	g.sess[cid] = s
	ice := g.pendICE[cid]
	delete(g.pendICE, cid)
	g.mu.Unlock()

	for _, c := range ice {
		_ = pc.AddICECandidate(c)
	}

	out, _ := json.Marshal(map[string]any{
		"type": "webrtc_answer",
		"payload": map[string]any{
			"type": ans.Type.String(),
			"sdp":  ans.SDP,
		},
	})
	peer.SendRTC(out)
}

func (g *Gateway) NotifyAnswerApplied(cid string) {
	g.mu.Lock()
	s, ok := g.sess[cid]
	if !ok || s == nil {
		g.mu.Unlock()
		return
	}
	need := s.waitInject && !s.injectDone
	if need {
		s.injectDone = true
	}
	g.mu.Unlock()

	if need {
		g.startRenegotiation(s, s.send)
	}
}

func (g *Gateway) addExistingRoomTracksToPeer(sub *session, pubID string) int {
	g.mu.Lock()
	list := g.tracks[pubID]
	g.mu.Unlock()

	n := 0
	for _, pt := range list {
		if sender, err := sub.pc.AddTrack(pt.local); err == nil {
			pt.subs[sub.connID] = sender
			n++
		}
	}
	return n
}

func (g *Gateway) onPublisherTrack(pub *session, tr *webrtc.TrackRemote) {
	// Создаем локальный трек для рассылки остальным
	local, err := webrtc.NewTrackLocalStaticRTP(tr.Codec().RTPCodecCapability, tr.ID(), tr.StreamID())
	if err != nil {
		return
	}

	pt := &pubTrack{
		roomID:    pub.roomID,
		pubConnID: pub.connID,
		pubUID:    pub.clientID,
		local:     local,
		subs:      make(map[string]*webrtc.RTPSender),
	}

	g.mu.Lock()
	g.tracks[pub.connID] = append(g.tracks[pub.connID], pt)

	// Сразу подписываем всех, кто уже в этой комнате
	var targets []*session
	for _, s := range g.sess {
		if s.connID != pub.connID && s.roomID == pub.roomID {
			targets = append(targets, s)
		}
	}
	g.mu.Unlock()

	for _, s := range targets {
		if sender, err := s.pc.AddTrack(local); err == nil {
			pt.subs[s.connID] = sender
			g.startRenegotiation(s, s.send)
		}
	}

	// Читаем пакеты от паблишера и пушим подписчикам
	buf := make([]byte, rtpReadBuf)
	for {
		n, _, err := tr.Read(buf)
		if err != nil {
			return
		}
		if _, err = local.Write(buf[:n]); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			return
		}
	}
}

func (g *Gateway) startRenegotiation(s *session, send SignalingSender) {
	s.renegMu.Lock()
	if s.renegActive {
		s.renegDirty = true
		s.renegMu.Unlock()
		return
	}
	s.renegActive = true
	s.renegMu.Unlock()

	go func() {
		defer func() {
			s.renegMu.Lock()
			s.renegActive = false
			if s.renegDirty {
				s.renegDirty = false
				s.renegMu.Unlock()
				g.startRenegotiation(s, send)
			} else {
				s.renegMu.Unlock()
			}
		}()

		// Генерим новый оффер, чтобы клиент увидел новые треки
		off, err := s.pc.CreateOffer(nil)
		if err != nil {
			return
		}
		if err = s.pc.SetLocalDescription(off); err != nil {
			return
		}

		b, _ := json.Marshal(map[string]any{
			"type":    "webrtc_renegotiate_offer",
			"room_id": s.roomID,
			"from":    "server",
			"payload": map[string]any{
				"type": off.Type.String(),
				"sdp":  off.SDP,
			},
		})
		send.SendRTC(b)
	}()
}

// Хендлеры для ICE и ответов на ренегоциацию
func (g *Gateway) HandleICE(cid string, payload []byte) {
	var init webrtc.ICECandidateInit
	if err := json.Unmarshal(payload, &init); err != nil {
		return
	}

	g.mu.Lock()
	s, ok := g.sess[cid]
	if !ok || s == nil {
		g.pendICE[cid] = append(g.pendICE[cid], init)
		g.mu.Unlock()
		return
	}
	g.mu.Unlock()
	_ = s.pc.AddICECandidate(init)
}

func (g *Gateway) HandleRenegotiateAnswer(cid string, payload []byte) {
	var ans webrtc.SessionDescription
	if err := json.Unmarshal(payload, &ans); err != nil {
		return
	}

	g.mu.Lock()
	s, ok := g.sess[cid]
	g.mu.Unlock()

	if ok && s != nil {
		_ = s.pc.SetRemoteDescription(ans)
	}
}

func (g *Gateway) sendErr(peer SignalingSender, code string) {
	b, _ := json.Marshal(map[string]string{"type": "error", "code": code})
	peer.SendRTC(b)
}
