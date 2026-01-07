package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"

	"chronicler/internal/config"
	"chronicler/internal/crypto"
	"chronicler/internal/model"
	"chronicler/internal/storage/objectstore"
	"chronicler/internal/storage/postgres"
)

var ErrBatchTooLarge = errors.New("batch size exceeds limit")
var ErrPayloadTooLarge = errors.New("payload size exceeds limit")

type IngestService struct {
	cfg     config.Config
	store   *postgres.Store
	objects *objectstore.Store
}

func NewIngestService(cfg config.Config, store *postgres.Store, objects *objectstore.Store) *IngestService {
	return &IngestService{cfg: cfg, store: store, objects: objects}
}

func (s *IngestService) IngestBatch(ctx context.Context, tenantID string, sourceSystem *string, batch model.BatchRequest) ([]model.Receipt, error) {
	if len(batch.Events) > s.cfg.MaxBatchSize {
		return nil, ErrBatchTooLarge
	}

	dek, err := s.store.GetOrCreateTenantKey(ctx, tenantID, s.cfg.MasterKey)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	entries := make([]postgres.LedgerEntry, 0, len(batch.Events))
	receipts := make([]model.Receipt, 0, len(batch.Events))

	for _, event := range batch.Events {
		payloadBytes, err := crypto.CanonicalJSON(event)
		if err != nil {
			return nil, err
		}
		if len(payloadBytes) > s.cfg.MaxPayloadBytes {
			return nil, ErrPayloadTooLarge
		}
		payloadHash := crypto.HashSHA256(payloadBytes)
		eventID := "evt_" + ulid.Make().String()

		payloadPtr, payloadSize, err := s.storePayload(ctx, tenantID, eventID, payloadBytes, dek)
		if err != nil {
			return nil, err
		}

		entry := postgres.LedgerEntry{
			TenantID:     tenantID,
			EventID:      eventID,
			ReceivedAt:   now,
			OccurredAt:   parseOccurredAt(event),
			SourceSystem: sourceSystem,
			PayloadHash:  payloadHash,
			PayloadPtr:   payloadPtr,
			PayloadSize:  payloadSize,
		}
		entries = append(entries, entry)
	}

	tx, err := s.store.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	cursor, err := s.store.GetCursorForUpdate(ctx, tx, tenantID)
	if err != nil {
		return nil, err
	}

	lastSeq := cursor.LastSeq
	prevChain := cursor.LastChainHash
	for i := range entries {
		lastSeq++
		entries[i].Seq = lastSeq
		entries[i].PrevChainHash = prevChain
		entries[i].ChainHash = crypto.ChainHash(entries[i].PayloadHash, prevChain, entries[i].ReceivedAt)
		if err := s.store.InsertLedgerEvent(ctx, tx, entries[i]); err != nil {
			return nil, err
		}
		receipts = append(receipts, model.Receipt{
			EventID:     entries[i].EventID,
			Seq:         entries[i].Seq,
			ReceivedAt:  entries[i].ReceivedAt,
			PayloadHash: entries[i].PayloadHash,
			ChainHash:   entries[i].ChainHash,
		})
		prevChain = &entries[i].ChainHash
	}

	if len(entries) > 0 {
		if err := s.store.UpdateCursor(ctx, tx, tenantID, lastSeq, entries[len(entries)-1].ChainHash); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return receipts, nil
}

func (s *IngestService) storePayload(ctx context.Context, tenantID, eventID string, payload []byte, dek []byte) (string, int, error) {
	encrypted, err := crypto.EncryptPayload(payload, dek)
	if err != nil {
		return "", 0, err
	}
	payloadBytes, err := crypto.MarshalEncryptedPayload(encrypted)
	if err != nil {
		return "", 0, err
	}
	key := fmt.Sprintf("payloads/%s/%s.json", tenantID, eventID)
	ptr, err := s.objects.PutBytes(ctx, key, "application/json", payloadBytes)
	if err != nil {
		return "", 0, err
	}
	return ptr, len(payloadBytes), nil
}

func parseOccurredAt(event map[string]any) *time.Time {
	value, ok := event["occurred_at"]
	if !ok {
		return nil
	}
	switch raw := value.(type) {
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil
		}
		return &parsed
	default:
		b, err := json.Marshal(raw)
		if err != nil {
			return nil
		}
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return nil
		}
		parsed, err := time.Parse(time.RFC3339Nano, str)
		if err != nil {
			return nil
		}
		return &parsed
	}
}
