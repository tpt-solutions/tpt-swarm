package config

import (
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL             string
	HTTPAddr                string
	GRPCAddr                string
	P2PAddr                 string
	SkillStoragePath        string
	FederatedWindowSeconds  int
	FederatedMinUpdates     int
}

func Load() *Config {
	return &Config{
		DatabaseURL:            getEnv("DATABASE_URL", "postgres://swarm:swarm_dev@localhost:5432/swarmdb"),
		HTTPAddr:               getEnv("HTTP_ADDR", "0.0.0.0:8080"),
		GRPCAddr:               getEnv("GRPC_ADDR", "0.0.0.0:9090"),
		P2PAddr:                getEnv("P2P_ADDR", "/ip4/0.0.0.0/tcp/4001"),
		SkillStoragePath:       getEnv("SKILL_STORAGE_PATH", "./data/skills"),
		FederatedWindowSeconds: getEnvInt("FEDERATED_WINDOW_SECONDS", 60),
		FederatedMinUpdates:    getEnvInt("FEDERATED_MIN_UPDATES", 2),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
