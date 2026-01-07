package config

import (
	"encoding/base64"
	"testing"
)

func TestLoadWithSigningKeyRotation(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db?sslmode=disable")
	t.Setenv("S3_ENDPOINT", "http://localhost:9000")
	t.Setenv("S3_BUCKET", "bucket")
	t.Setenv("MASTER_KEY_B64", base64.StdEncoding.EncodeToString(make([]byte, 32)))

	keyA := base64.StdEncoding.EncodeToString(make([]byte, 64))
	keyBBytes := make([]byte, 64)
	keyBBytes[0] = 1
	keyB := base64.StdEncoding.EncodeToString(keyBBytes)
	t.Setenv("EXPORT_SIGNING_KEYS_B64", "key-a:"+keyA+",key-b:"+keyB)
	t.Setenv("EXPORT_SIGNING_ACTIVE_KID", "key-b")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.ExportSigningKeyID != "key-b" {
		t.Fatalf("expected active key id key-b, got %q", cfg.ExportSigningKeyID)
	}
	if len(cfg.ExportSigningKeys) != 2 {
		t.Fatalf("expected 2 signing keys, got %d", len(cfg.ExportSigningKeys))
	}
	if len(cfg.ExportSigningKey) != 64 {
		t.Fatalf("expected active signing key length 64, got %d", len(cfg.ExportSigningKey))
	}
}
