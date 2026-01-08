package postgres

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/oklog/ulid/v2"
)

func TestCreateTenantKeyReturnsPersistedKeyOnConflict(t *testing.T) {
	requireIntegration(t)
	databaseURL := loadDatabaseURL(t)
	masterKey := loadMasterKey(t)

	store, err := New(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	defer store.Close()

	tenantID := "test_" + ulid.Make().String()
	existingDek, existingWrapped, err := wrapKey(masterKey)
	if err != nil {
		t.Fatalf("wrap key: %v", err)
	}

	_, err = store.pool.Exec(context.Background(), `
		INSERT INTO tenant_keys (tenant_id, dek_wrapped, created_at)
		VALUES ($1, $2, NOW())
	`, tenantID, existingWrapped)
	if err != nil {
		t.Fatalf("insert tenant key: %v", err)
	}

	returnedDek, err := store.createTenantKey(context.Background(), tenantID, masterKey)
	if err != nil {
		t.Fatalf("create tenant key: %v", err)
	}
	if !bytes.Equal(returnedDek, existingDek) {
		t.Fatalf("expected existing DEK to be returned")
	}

	var storedWrapped []byte
	if err := store.pool.QueryRow(context.Background(), `
		SELECT dek_wrapped
		FROM tenant_keys
		WHERE tenant_id = $1
	`, tenantID).Scan(&storedWrapped); err != nil {
		t.Fatalf("select tenant key: %v", err)
	}
	storedDek, err := unwrapKey(masterKey, storedWrapped)
	if err != nil {
		t.Fatalf("unwrap stored key: %v", err)
	}
	if !bytes.Equal(returnedDek, storedDek) {
		t.Fatalf("expected returned DEK to match stored key")
	}
}

func requireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("INTEGRATION_TESTS") == "" {
		t.Skip("set INTEGRATION_TESTS=1 to run integration tests")
	}
}

func loadDatabaseURL(t *testing.T) string {
	t.Helper()
	loadDotEnv(t)
	if value := os.Getenv("TEST_DATABASE_URL"); value != "" {
		_ = os.Setenv("DATABASE_URL", value)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required")
	}
	return databaseURL
}

func loadMasterKey(t *testing.T) []byte {
	t.Helper()
	if os.Getenv("MASTER_KEY_B64") == "" {
		_ = os.Setenv("MASTER_KEY_B64", randomB64(t, 32))
	}
	raw, err := base64.StdEncoding.DecodeString(os.Getenv("MASTER_KEY_B64"))
	if err != nil {
		t.Fatalf("decode MASTER_KEY_B64: %v", err)
	}
	return raw
}

func randomB64(t *testing.T, size int) string {
	t.Helper()
	raw := make([]byte, size)
	for i := range raw {
		raw[i] = byte(i*31 + 7)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func loadDotEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("DATABASE_URL") != "" {
		return
	}
	path := findDotEnv(t)
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte("#")) {
			continue
		}
		parts := bytes.SplitN(trimmed, []byte("="), 2)
		if len(parts) != 2 {
			continue
		}
		key := string(bytes.TrimSpace(parts[0]))
		value := string(bytes.TrimSpace(parts[1]))
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
}

func findDotEnv(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		path := filepath.Join(wd, ".env")
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := filepath.Dir(wd)
		if parent == wd {
			return ""
		}
		wd = parent
	}
}
