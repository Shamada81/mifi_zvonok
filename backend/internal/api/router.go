package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/rs/cors"
	"go.uber.org/zap"

	"mifi/backend/internal/room"
	"mifi/backend/internal/signaling"
)

func NewRouter(log *zap.Logger, hub *signaling.Hub, rooms *room.Manager) http.Handler {
	mux := http.NewServeMux()

	// Простой хелсчек. Если Redis (rooms) отвалился — сигналим об этом.
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		res := map[string]string{"status": "ok", "redis": "ok"}

		if rooms != nil {
			// Тайм-аут 2с, чтобы Redis «ушел в себя»
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			if err := rooms.Ping(ctx); err != nil {
				res["redis"] = "down"
				w.WriteHeader(http.StatusServiceUnavailable)
				log.Warn("health_check_fail", zap.Error(err))
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(res)
	})

	signaling.RegisterWS(mux, log, hub)
	registerDevWebSocketTest(mux)
	registerDevWebRTCPage(mux)

	c := cors.New(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000", "http://127.0.0.1:3000"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
		Debug:            false,
	})

	finalHandler := wrapLog(log, c.Handler(mux))

	return finalHandler
}

// Обертка логирования запроса
func wrapLog(log *zap.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Info("api_request",
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.String("addr", r.RemoteAddr),
		)
		next.ServeHTTP(w, r)
	})
}
