package signaling

import (
	"net/http"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  2048, // Чуть увеличим буфер для стабильности
	WriteBufferSize: 2048,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// RegisterWS Вешает хендлер /ws на переданный mux
func RegisterWS(mux *http.ServeMux, log *zap.Logger, hub *Hub) {
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Debug("ws_upgrade_err", zap.Error(err))
			return
		}

		// Создаем клиента и запускаем воркеры
		c := newClient(hub, log, conn)

		// Пишущий воркер в фоне, читающий — блокирует текущую горутину
		go c.writePump()
		c.readPump()
	})
}
