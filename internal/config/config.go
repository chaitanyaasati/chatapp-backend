package config

import (
	"log"
	"os"
)

// Config holds all runtime configuration, loaded from environment variables.
type Config struct {
	Port        string
	DatabaseURL string
	RedisURL    string
	JWTSecret   string

	// Google Cloud Storage
	GCSBucket          string
	GCSCredentialsFile string // path to service-account JSON; empty = use ADC
	GCSEmulatorHost    string // e.g. "http://localhost:4443" for fake-gcs-server (local dev)
	GCSPublicBaseURL   string // base URL used to build the returned object URL
}

// Load reads configuration from the environment, applying sensible defaults
// for local development.
func Load() *Config {
	cfg := &Config{
		Port:               getEnv("PORT", "8080"),
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://chatapp:chatapp@localhost:5432/chatapp?sslmode=disable"),
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:          getEnv("JWT_SECRET", "dev-insecure-secret-change-me"),
		GCSBucket:          getEnv("GCS_BUCKET", "chatapp-images"),
		GCSCredentialsFile: getEnv("GCS_CREDENTIALS_FILE", ""),
		GCSEmulatorHost:    getEnv("STORAGE_EMULATOR_HOST", ""),
		GCSPublicBaseURL:   getEnv("GCS_PUBLIC_BASE_URL", ""),
	}

	if cfg.JWTSecret == "dev-insecure-secret-change-me" {
		log.Println("WARNING: using default JWT secret; set JWT_SECRET in production")
	}
	return cfg
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
