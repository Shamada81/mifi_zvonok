package signaling

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512 << 10
)

type Client struct {
	hub    *Hub
	log    *zap.Logger
	conn   *websocket.Conn
	send   chan []byte
	connID string
	id     string
	roomID string
}

func newClient(hub *Hub, log *zap.Logger, conn *websocket.Conn) *Client {
	// Генерим уникальный ID для сессии (SFU ключ)
	rnd := make([]byte, 16)
	_, _ = rand.Read(rnd)

	return &Client{
		hub:  hub,
		log:  log,
		conn: conn,
		// Буфер побольше, чтобы не терять пакеты при ренегоциации WebRTC
		send:   make(chan []byte, 2048),
		connID: hex.EncodeToString(rnd),
	}
}

func (c *Client) SendRTC(data []byte) bool {
	return c.enqueue(data)
}

func (c *Client) enqueue(data []byte) bool {
	select {
	case c.send <- data:
		return true
	default:
		// Очередь забита — дропаем пакет
		return false
	}
}

func (c *Client) readPump() {
	defer func() {
		// Чистим за собой при дисконнекте
		c.hub.CloseWebRTC(c.connID)
		if c.roomID != "" && c.id != "" {
			if c.hub.unregister(c.roomID, c.id, c.connID) {
				leave, _ := json.Marshal(ServerPush{Type: "peer_left", RoomID: c.roomID, From: c.id})
				c.hub.BroadcastExcept(c.roomID, c.id, leave)
			}
		}
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			break
		}

		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			c.sendErr("invalid_json")
			continue
		}

		c.processMessage(&env)
	}
}

func (c *Client) processMessage(env *Envelope) {
	// Роутинг сообщений
	switch env.Type {
	case TypeJoinRoom:
		c.onJoin(env)
	case TypeLeaveRoom:
		c.onLeave()
	case TypeWebRTCOffer, TypeWebRTCICE, TypeWebRTCRenegotiateAnswer, TypeWebRTCAnswerApplied:
		c.onWebRTC(env)
	case TypeOffer, TypeAnswer, TypeICECandidate, TypeChatMessage:
		c.onRelay(env)
	default:
		c.sendErr("unknown_msg_type")
	}
}

func (c *Client) onWebRTC(env *Envelope) {
	if c.hub.rtc == nil || c.roomID == "" {
		c.sendErr("webrtc_unavailable")
		return
	}

	switch env.Type {
	case TypeWebRTCOffer:
		c.hub.rtc.HandleOffer(c, c.connID, c.roomID, c.id, env.Payload)
	case TypeWebRTCICE:
		c.hub.rtc.HandleICE(c.connID, env.Payload)
	case TypeWebRTCRenegotiateAnswer:
		c.hub.rtc.HandleRenegotiateAnswer(c.connID, env.Payload)
	case TypeWebRTCAnswerApplied:
		c.hub.rtc.NotifyAnswerApplied(c.connID)
	}
}

func (c *Client) onJoin(env *Envelope) {
	if env.RoomID == "" || env.From == "" {
		c.sendErr("missing_params")
		return
	}
	if c.id != "" {
		c.sendErr("already_in_room")
		return
	}

	c.id, c.roomID = env.From, env.RoomID
	c.hub.register(c.roomID, c.id, c)

	// Шлем подтверждение со списком пиров
	peers := c.hub.PeerIDs(c.roomID, c.id)
	ack, _ := json.Marshal(map[string]any{
		"type": "joined", "room_id": c.roomID, "your_id": c.id, "peers": peers,
	})
	c.enqueue(ack)

	// Оповещаем остальных
	push, _ := json.Marshal(ServerPush{Type: "peer_joined", RoomID: c.roomID, From: c.id})
	c.hub.BroadcastExcept(c.roomID, c.id, push)
}

func (c *Client) onLeave() {
	if c.roomID == "" {
		return
	}

	rid, uid := c.roomID, c.id
	if c.hub.unregister(rid, uid, c.connID) {
		msg, _ := json.Marshal(ServerPush{Type: "peer_left", RoomID: rid, From: uid})
		c.hub.BroadcastExcept(rid, uid, msg)
	}
	c.roomID, c.id = "", ""
}

func (c *Client) onRelay(env *Envelope) {
	if c.roomID == "" || env.RoomID != c.roomID {
		c.sendErr("room_mismatch")
		return
	}

	out, _ := json.Marshal(env)
	if env.Target != "" {
		if !c.hub.sendRaw(c.roomID, env.Target, out) {
			c.sendErr("target_not_found")
		}
		return
	}
	c.hub.BroadcastExcept(c.roomID, c.id, out)
}

func (c *Client) sendErr(code string) {
	b, _ := json.Marshal(map[string]string{"type": "error", "code": code})
	c.enqueue(b)
}

func (c *Client) writePump() {
	t := time.NewTicker(pingPeriod)
	defer t.Stop()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-t.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
