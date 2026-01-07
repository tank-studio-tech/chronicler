package integration

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oklog/ulid/v2"

	"chronicler/internal/model"
	"chronicler/internal/service"
	"chronicler/internal/storage/objectstore"
	"chronicler/internal/storage/postgres"
)

func TestIngestAndVerify(t *testing.T) {
	requireIntegration(t)
	ensureKeys(t)
	cfg := loadConfig(t)

	store, err := postgres.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	defer store.Close()

	s3Client := newS3Client(t, cfg)
	ensureBucket(t, s3Client, cfg.S3Bucket)
	objects := objectstore.New(s3Client, cfg.S3Bucket)

	tenantID := "test_" + ulid.Make().String()
	if err := store.EnsureTenant(context.Background(), tenantID); err != nil {
		t.Fatalf("ensure tenant: %v", err)
	}

	ingest := service.NewIngestService(cfg, store, objects)
	verify := service.NewVerifyService(store)

	batch := model.BatchRequest{
		Events: []map[string]any{
			{
				"event_type":  "deploy",
				"occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
				"actor":       map[string]any{"type": "user", "id": "u_123"},
				"subject":     map[string]any{"type": "service", "id": "svc_1"},
				"metadata":    map[string]any{"env": "test"},
			},
		},
	}

	receipts, err := ingest.IngestBatch(context.Background(), tenantID, nil, batch)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if len(receipts) != 1 {
		t.Fatalf("expected 1 receipt, got %d", len(receipts))
	}
	if !strings.HasPrefix(receipts[0].EventID, "evt_") {
		t.Fatalf("unexpected event id: %s", receipts[0].EventID)
	}

	verifyResp, err := verify.Verify(context.Background(), tenantID, receipts[0].PayloadHash)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !verifyResp.Exists || !verifyResp.Valid {
		t.Fatalf("expected valid verify response: %+v", verifyResp)
	}
}

func TestIdempotencyReturnsSameReceipts(t *testing.T) {
	requireIntegration(t)
	ensureKeys(t)
	cfg := loadConfig(t)

	store, err := postgres.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	defer store.Close()

	s3Client := newS3Client(t, cfg)
	ensureBucket(t, s3Client, cfg.S3Bucket)
	objects := objectstore.New(s3Client, cfg.S3Bucket)

	tenantID := "test_" + ulid.Make().String()
	if err := store.EnsureTenant(context.Background(), tenantID); err != nil {
		t.Fatalf("ensure tenant: %v", err)
	}

	ingest := service.NewIngestService(cfg, store, objects)
	idempotency := service.NewIdempotencyService(store, ingest, cfg.IdempotencyTTL)

	batch := model.BatchRequest{
		Events: []map[string]any{
			{"event_type": "test", "metadata": map[string]any{"run": "1"}},
		},
	}

	key := "idem_" + ulid.Make().String()
	first, err := idempotency.IngestWithIdempotency(context.Background(), tenantID, key, nil, batch)
	if err != nil {
		t.Fatalf("idempotency first: %v", err)
	}
	second, err := idempotency.IngestWithIdempotency(context.Background(), tenantID, key, nil, batch)
	if err != nil {
		t.Fatalf("idempotency second: %v", err)
	}
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("expected 1 receipt each")
	}
	if first[0].EventID != second[0].EventID {
		t.Fatalf("expected same event id, got %s vs %s", first[0].EventID, second[0].EventID)
	}

	count := countLedgerEvents(t, cfg.DatabaseURL, tenantID)
	if count != 1 {
		t.Fatalf("expected 1 ledger event, got %d", count)
	}
}

func countLedgerEvents(t *testing.T, databaseURL, tenantID string) int {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	defer pool.Close()

	var count int
	if err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*)
		FROM ledger_events
		WHERE tenant_id = $1
	`, tenantID).Scan(&count); err != nil {
		t.Fatalf("count ledger events: %v", err)
	}
	return count
}

func TestVerifyNotFound(t *testing.T) {
	requireIntegration(t)
	ensureKeys(t)
	cfg := loadConfig(t)

	store, err := postgres.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	defer store.Close()

	tenantID := "test_" + ulid.Make().String()
	if err := store.EnsureTenant(context.Background(), tenantID); err != nil {
		t.Fatalf("ensure tenant: %v", err)
	}

	verify := service.NewVerifyService(store)
	resp, err := verify.Verify(context.Background(), tenantID, "sha256:deadbeef")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if resp.Exists {
		out, _ := json.Marshal(resp)
		t.Fatalf("expected not found, got %s", string(out))
	}
}
