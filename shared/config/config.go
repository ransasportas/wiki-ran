package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	TemporalHost      string
	TemporalNamespace string

	ListenAddr string

	MaxConcurrentActivities int
	MaxConcurrentWorkflows  int
	WikipediaTimeout        time.Duration
}

func Load() *Config {
	return &Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnvInt("DB_PORT", 5432),
		DBUser:     getEnv("DB_USER", "wiki"),
		DBPassword: getEnv("DB_PASSWORD", "wiki"),
		DBName:     getEnv("DB_NAME", "wikidb"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),

		TemporalHost:      getEnv("TEMPORAL_HOST", "localhost:7233"),
		TemporalNamespace: getEnv("TEMPORAL_NAMESPACE", "default"),

		ListenAddr: getEnv("LISTEN_ADDR", ":8081"),

		MaxConcurrentActivities: getEnvInt("MAX_CONCURRENT_ACTIVITIES", 10),
		MaxConcurrentWorkflows:  getEnvInt("MAX_CONCURRENT_WORKFLOWS", 5),
		WikipediaTimeout:        getEnvDuration("WIKIPEDIA_TIMEOUT", 20*time.Second),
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

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
