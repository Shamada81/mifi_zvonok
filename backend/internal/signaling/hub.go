package signaling

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"

	"mifi/backend/internal/room"
	"mifi/backend/internal/sfu"
)

type Hub struct {
	mu    sync.RWMutex
	log   *zap.Logger
	rooms map[string]map[string]*Client // roomID -> clientID -> client
	rtc   *sfu.Gateway
	redis *room.Manager
}

func NewHub(log *zap.Logger, rtc *sfu.Gateway, redis *room.Manager) *Hub {
	return &Hub{
		log:   log,
		rooms: make(map[string]map[string]*Client),
		rtc:   rtc,
		redis: redis,
	}
}

// AttachRTC прокидывает SFU гейтвей после инициализации
func (h *Hub) AttachRTC(g *sfu.Gateway) {
	h.mu.Lock()
	h.rtc = g
	h.mu.Unlock()
}

// RTCPeers достает список участников для SFU (рассылка треков)
func (h *Hub) RTCPeers(rid, skipConn string) []sfu.RoomPeer {
	h.mu.RLock()
	defer h.mu.RUnlock()

	m, ok := h.rooms[rid]
	if !ok {
		return nil
	}

	peers := make([]sfu.RoomPeer, 0, len(m))
	for _, c := range m {
		if c.connID == skipConn {
			continue
		}
		peers = append(peers, sfu.RoomPeer{ConnID: c.connID, Send: c})
	}
	return peers
}

func (h *Hub) CloseWebRTC(cid string) {
	if h.rtc != nil {
		h.rtc.CloseConn(cid)
	}
}

func (h *Hub) register(rid, uid string, c *Client) {
	h.mu.Lock()
	if _, ok := h.rooms[rid]; !ok {
		h.rooms[rid] = make(map[string]*Client)
	}
	h.rooms[rid][uid] = c
	h.mu.Unlock()

	if h.redis != nil {
		// Синкаем в Redis отдельно, чтобы не блочить память
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := h.redis.AddMember(ctx, rid, uid); err != nil {
				h.log.Warn("redis_add_err", zap.Error(err), zap.String("rid", rid))
			}
		}()
	}

	h.log.Info("join", zap.String("rid", rid), zap.String("uid", uid))
}

func (h *Hub) unregister(rid, uid, cid string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	m, ok := h.rooms[rid]
	if !ok {
		return false
	}
	curr, exists := m[uid]
	if !exists {
		return false
	}

	// Если cid пустой — удаляем. Если нет — проверяем на "гонку" переподключения.
	if cid != "" && curr.connID != cid {
		return false
	}

	delete(m, uid)
	if len(m) == 0 {
		delete(h.rooms, rid)
	}

	if h.redis != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = h.redis.RemoveMember(ctx, rid, uid)
	}

	h.log.Info("leave", zap.String("rid", rid), zap.String("uid", uid))
	return true
}

func (h *Hub) PeerIDs(rid, skip string) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	m, ok := h.rooms[rid]
	if !ok {
		return nil
	}

	ids := make([]string, 0, len(m))
	for id := range m {
		if id != skip {
			ids = append(ids, id)
		}
	}
	return ids
}

func (h *Hub) sendRaw(rid, target string, data []byte) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	m, ok := h.rooms[rid]
	if !ok {
		return false
	}
	c, ok := m[target]
	if !ok {
		return false
	}
	return c.enqueue(data)
}

func (h *Hub) BroadcastExcept(rid, skip string, data []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	m, ok := h.rooms[rid]
	if !ok {
		return
	}
	for id, c := range m {
		if id != skip {
			_ = c.enqueue(data)
		}
	}
}
