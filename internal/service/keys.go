package service

import (
	"context"
	"errors"
	"fmt"

	"chronicler/internal/config"
	"chronicler/internal/crypto"
	"chronicler/internal/model"
)

var ErrSigningKeyNotFound = errors.New("signing key not found")

type SigningKeyService struct {
	cfg config.Config
}

func NewSigningKeyService(cfg config.Config) *SigningKeyService {
	return &SigningKeyService{cfg: cfg}
}

func (s *SigningKeyService) GetPublicKey(_ context.Context, keyID string) (model.SigningKey, error) {
	privateKey, ok := s.cfg.ExportSigningKeys[keyID]
	if !ok {
		return model.SigningKey{}, ErrSigningKeyNotFound
	}
	publicKey, err := crypto.PublicKeyEd25519(privateKey)
	if err != nil {
		return model.SigningKey{}, fmt.Errorf("derive public key: %w", err)
	}
	return model.SigningKey{
		KeyID:     keyID,
		Algorithm: "Ed25519",
		Encoding:  "base64",
		PublicKey: publicKey,
	}, nil
}
