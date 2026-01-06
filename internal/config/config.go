package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Env                string
	HTTPAddr           string
	DatabaseURL        string
	S3Endpoint         string
	S3Region           string
	S3Bucket           string
	S3AccessKeyID      string
	S3SecretAccessKey  string
	MasterKey          []byte
	ExportSigningKey   []byte
	MaxBatchSize       int
	MaxPayloadBytes    int
	RateLimitPerMinute int
	ExportWorkerSleep  time.Duration
	IdempotencyTTL     time.Duration
	ExportPageSize     int
}

func Load() (Config, error) {
	cfg := Config{
		Env:                getEnv("ENV", "dev"),
		HTTPAddr:           getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		S3Endpoint:         os.Getenv("S3_ENDPOINT"),
		S3Region:           getEnv("S3_REGION", "us-east-1"),
		S3Bucket:           os.Getenv("S3_BUCKET"),
		S3AccessKeyID:      os.Getenv("S3_ACCESS_KEY_ID"),
		S3SecretAccessKey:  os.Getenv("S3_SECRET_ACCESS_KEY"),
		MaxBatchSize:       getEnvInt("MAX_BATCH_SIZE", 500),
		MaxPayloadBytes:    getEnvInt("MAX_PAYLOAD_BYTES", 16*1024),
		RateLimitPerMinute: getEnvInt("RATE_LIMIT_PER_MIN", 600),
		ExportWorkerSleep:  getEnvDuration("EXPORT_WORKER_SLEEP", 2*time.Second),
		IdempotencyTTL:     getEnvDuration("IDEMPOTENCY_TTL", 24*time.Hour),
		ExportPageSize:     getEnvInt("EXPORT_PAGE_SIZE", 1000),
	}

	if cfg.DatabaseURL == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	if cfg.S3Endpoint == "" || cfg.S3Bucket == "" {
		return cfg, errors.New("S3_ENDPOINT and S3_BUCKET are required")
	}
	masterKeyB64 := os.Getenv("MASTER_KEY_B64")
	if masterKeyB64 == "" {
		return cfg, errors.New("MASTER_KEY_B64 is required")
	}
	masterKey, err := base64.StdEncoding.DecodeString(masterKeyB64)
	if err != nil {
		return cfg, fmt.Errorf("decode MASTER_KEY_B64: %w", err)
	}
	if len(masterKey) != 32 {
		return cfg, fmt.Errorf("MASTER_KEY_B64 must decode to 32 bytes, got %d", len(masterKey))
	}
	cfg.MasterKey = masterKey

	signingKeyB64 := os.Getenv("EXPORT_SIGNING_KEY_B64")
	if signingKeyB64 == "" {
		return cfg, errors.New("EXPORT_SIGNING_KEY_B64 is required")
	}
	signingKey, err := base64.StdEncoding.DecodeString(signingKeyB64)
	if err != nil {
		return cfg, fmt.Errorf("decode EXPORT_SIGNING_KEY_B64: %w", err)
	}
	if len(signingKey) != 64 {
		return cfg, fmt.Errorf("EXPORT_SIGNING_KEY_B64 must decode to 64 bytes ed25519 private key")
	}
	cfg.ExportSigningKey = signingKey

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			return parsed
		}
	}
	return fallback
}
