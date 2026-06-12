package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/redis/go-redis/v9"

	"mifi/backend/internal/api"
	"mifi/backend/internal/config"
	"mifi/backend/internal/logger"
	"mifi/backend/internal/room"
	"mifi/backend/internal/sfu"
	"mifi/backend/internal/signaling"

	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic("config_err: " + err.Error())
	}

	log, err := logger.New(cfg.Env)

	if err != nil {
		panic("logger_err: " + err.Error())
	}

	defer log.Sync()

	var rooms *room.Manager

	if cfg.RedisHost != "" {
		rdb := redis.NewClient(&redis.Options{
			Addr:     cfg.RedisHost,
			Password: cfg.RedisPass,
			DB:       cfg.RedisDB,
		})

		pCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)

		if err := rdb.Ping(pCtx).Err(); err != nil {
			cancel()
			log.Fatal("redis_ping", zap.String("host", cfg.RedisHost), zap.Error(err))
		}

		cancel()

		rooms = room.NewManager(rdb)

		defer rdb.Close()

		log.Info("redis_ready", zap.String("host", cfg.RedisHost))
	}

	hub := signaling.NewHub(log, nil, rooms)

	gateWay := sfu.NewGateway(log, hub, getICEServer(cfg))
	hub.AttachRTC(gateWay)

	server := &http.Server{
		Addr:         cfg.Addr,
		Handler:      api.NewRouter(log, hub, rooms),
		ReadTimeout:  20 * time.Second,
		WriteTimeout: 20 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Info("server_listen", zap.String("addr", cfg.Addr))

		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("listen", zap.Error(err))
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Info("stopping_server")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Error("shutdown_err", zap.Error(err))
		_ = server.Close()
	}

	log.Info("bye")
}

func getICEServer(cfg *config.Config) []webrtc.ICEServer {
	ice := []webrtc.ICEServer{
		{URLs: []string{"stun:stun.l.google.com:19302"}},
	}

	raw := strings.TrimSpace(cfg.TurnURL)
	if raw == "" {
		return ice
	}

	var turnURLs []string
	for _, u := range strings.Split(raw, ",") {
		val := strings.TrimSpace(u)

		if val != "" {
			turnURLs = append(turnURLs, val)
		}
	}

	if len(turnURLs) > 0 {
		ice = append(ice, webrtc.ICEServer{
			URLs:       turnURLs,
			Username:   cfg.TurnUser,
			Credential: cfg.TurnPass,
		})
	}

	return ice
}
