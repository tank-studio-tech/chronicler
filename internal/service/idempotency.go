package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"notaris-api/internal/model"
	"notaris-api/internal/storage/postgres"
)

type IdempotencyService struct {
	store  *postgres.Store
	ingest *IngestService
	ttl    time.Duration
}

func NewIdempotencyService(store *postgres.Store, ingest *IngestService, ttl time.Duration) *IdempotencyService {
	return &IdempotencyService{store: store, ingest: ingest, ttl: ttl}
}

func (s *IdempotencyService) IngestWithIdempotency(ctx context.Context, tenantID, key string, sourceSystem *string, batch model.BatchRequest) ([]model.Receipt, error) {
	payload, err := s.store.GetIdempotencyResponse(ctx, tenantID, key, s.ttl)
	if err == nil {
		var response struct {
			Receipts []model.Receipt `json:"receipts"`
		}
		if err := json.Unmarshal(payload, &response); err != nil {
			return nil, err
		}
		return response.Receipts, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	receipts, err := s.ingest.IngestBatch(ctx, tenantID, sourceSystem, batch)
	if err != nil {
		return nil, err
	}
	response := struct {
		Receipts []model.Receipt `json:"receipts"`
	}{Receipts: receipts}
	stored, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	if err := s.store.SaveIdempotencyResponse(ctx, tenantID, key, stored); err != nil {
		return nil, err
	}
	return receipts, nil
}
