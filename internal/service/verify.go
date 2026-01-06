package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"notaris-api/internal/crypto"
	"notaris-api/internal/model"
	"notaris-api/internal/storage/postgres"
)

type VerifyService struct {
	store *postgres.Store
}

func NewVerifyService(store *postgres.Store) *VerifyService {
	return &VerifyService{store: store}
}

func (s *VerifyService) Verify(ctx context.Context, tenantID, payloadHash string) (model.VerifyResponse, error) {
	entry, err := s.store.FindByPayloadHash(ctx, tenantID, payloadHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.VerifyResponse{Exists: false}, nil
		}
		return model.VerifyResponse{}, err
	}

	expected := crypto.ChainHash(entry.PayloadHash, entry.PrevChainHash, entry.ReceivedAt)
	valid := expected == entry.ChainHash
	return model.VerifyResponse{
		Exists:     true,
		Valid:      valid,
		EventID:    entry.EventID,
		Seq:        entry.Seq,
		ReceivedAt: entry.ReceivedAt,
		ChainHash:  entry.ChainHash,
	}, nil
}
