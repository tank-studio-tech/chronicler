package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env                  string
	HTTPAddr             string
	DatabaseURL          string
	S3Endpoint           string
	S3Region             string
	S3Bucket             string
	S3AccessKeyID        string
	S3SecretAccessKey    string
	MasterKey            []byte
	ExportSigningKey     []byte
	ExportSigningKeyID   string
	ExportSigningKeys    map[string][]byte
	DefaultTenantID      string
	MaxBatchSize         int
	MaxPayloadBytes      int
	ExportWorkerSleep    time.Duration
	IdempotencyTTL       time.Duration
	ExportPageSize       int
	OtelEnabled          bool
	OtelServiceName      string
	OtelServiceVersion   string
	OtelExporterEndpoint string
}

func Load() (Config, error) {
	cfg := Config{
		Env:                  getEnv("ENV", "dev"),
		HTTPAddr:             getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		S3Endpoint:           os.Getenv("S3_ENDPOINT"),
		S3Region:             getEnv("S3_REGION", "us-east-1"),
		S3Bucket:             os.Getenv("S3_BUCKET"),
		S3AccessKeyID:        os.Getenv("S3_ACCESS_KEY_ID"),
		S3SecretAccessKey:    os.Getenv("S3_SECRET_ACCESS_KEY"),
		DefaultTenantID:      getEnv("DEFAULT_TENANT_ID", "default"),
		MaxBatchSize:         getEnvInt("MAX_BATCH_SIZE", 500),
		MaxPayloadBytes:      getEnvInt("MAX_PAYLOAD_BYTES", 16*1024),
		ExportWorkerSleep:    getEnvDuration("EXPORT_WORKER_SLEEP", 2*time.Second),
		IdempotencyTTL:       getEnvDuration("IDEMPOTENCY_TTL", 24*time.Hour),
		ExportPageSize:       getEnvInt("EXPORT_PAGE_SIZE", 1000),
		OtelEnabled:          getEnvBool("OTEL_ENABLED", false),
		OtelServiceName:      getEnv("OTEL_SERVICE_NAME", "chronicler"),
		OtelServiceVersion:   getEnv("OTEL_SERVICE_VERSION", ""),
		OtelExporterEndpoint: os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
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

	signingKeysSpec := strings.TrimSpace(os.Getenv("EXPORT_SIGNING_KEYS_B64"))
	if signingKeysSpec != "" {
		signingKeys, err := parseSigningKeys(signingKeysSpec)
		if err != nil {
			return cfg, err
		}
		activeKeyID := strings.TrimSpace(os.Getenv("EXPORT_SIGNING_ACTIVE_KID"))
		if activeKeyID == "" {
			return cfg, errors.New("EXPORT_SIGNING_ACTIVE_KID is required when EXPORT_SIGNING_KEYS_B64 is set")
		}
		activeKey, ok := signingKeys[activeKeyID]
		if !ok {
			return cfg, fmt.Errorf("EXPORT_SIGNING_ACTIVE_KID %q not found in EXPORT_SIGNING_KEYS_B64", activeKeyID)
		}
		cfg.ExportSigningKeys = signingKeys
		cfg.ExportSigningKey = activeKey
		cfg.ExportSigningKeyID = activeKeyID
	} else {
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
		keyID := getEnv("EXPORT_SIGNING_KEY_ID", "v0.1")
		cfg.ExportSigningKeys = map[string][]byte{keyID: signingKey}
		cfg.ExportSigningKey = signingKey
		cfg.ExportSigningKeyID = keyID
	}

	return cfg, nil
}

func parseSigningKeys(spec string) (map[string][]byte, error) {
	keys := map[string][]byte{}
	entries := strings.Split(spec, ",")
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid EXPORT_SIGNING_KEYS_B64 entry %q", entry)
		}
		keyID := strings.TrimSpace(parts[0])
		keyB64 := strings.TrimSpace(parts[1])
		if keyID == "" || keyB64 == "" {
			return nil, fmt.Errorf("invalid EXPORT_SIGNING_KEYS_B64 entry %q", entry)
		}
		if _, exists := keys[keyID]; exists {
			return nil, fmt.Errorf("duplicate EXPORT_SIGNING_KEYS_B64 key id %q", keyID)
		}
		signingKey, err := base64.StdEncoding.DecodeString(keyB64)
		if err != nil {
			return nil, fmt.Errorf("decode EXPORT_SIGNING_KEYS_B64 for %q: %w", keyID, err)
		}
		if len(signingKey) != 64 {
			return nil, fmt.Errorf("EXPORT_SIGNING_KEYS_B64 %q must decode to 64 bytes ed25519 private key", keyID)
		}
		keys[keyID] = signingKey
	}
	if len(keys) == 0 {
		return nil, errors.New("EXPORT_SIGNING_KEYS_B64 must include at least one key")
	}
	return keys, nil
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

func getEnvBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
