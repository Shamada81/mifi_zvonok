package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr      string
	Env       string
	RedisHost string
	RedisPass string
	RedisDB   int
	// для coturn-а
	TurnURL  string
	TurnUser string
	TurnPass string
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	db := 0
	if s := os.Getenv("REDIS_DB"); s != "" {
		db, _ = strconv.Atoi(s)
	}

	return &Config{
		Addr:      getEnv("HTTP_ADDR", ":8080"),
		Env:       getEnv("APP_ENV", "development"),
		RedisHost: os.Getenv("REDIS_ADDR"),
		RedisPass: os.Getenv("REDIS_PASSWORD"),
		RedisDB:   db,
		TurnURL:   os.Getenv("TURN_URL"),
		TurnUser:  os.Getenv("TURN_USERNAME"),
		TurnPass:  os.Getenv("TURN_PASSWORD"),
	}, nil
}
