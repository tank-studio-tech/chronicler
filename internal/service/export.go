package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"

	"chronicler/internal/config"
	"chronicler/internal/crypto"
	"chronicler/internal/model"
	"chronicler/internal/storage/postgres"
)

type ExportService struct {
	store *postgres.Store
	cfg   config.Config
}

func NewExportService(cfg config.Config, store *postgres.Store) *ExportService {
	return &ExportService{cfg: cfg, store: store}
}

func (s *ExportService) CreateJob(ctx context.Context, tenantID string, request model.ExportRequest) (model.ExportJob, error) {
	job := postgres.ExportJob{
		ExportID:    "exp_" + ulid.Make().String(),
		TenantID:    tenantID,
		Status:      "queued",
		RequestedAt: time.Now().UTC(),
		RangeStart:  request.RangeStart,
		RangeEnd:    request.RangeEnd,
		Format:      request.Format,
	}
	if err := s.store.CreateExportJob(ctx, job); err != nil {
		return model.ExportJob{}, err
	}
	return mapExportJob(job), nil
}

func (s *ExportService) GetJob(ctx context.Context, tenantID, exportID string) (model.ExportJob, error) {
	job, err := s.store.GetExportJob(ctx, tenantID, exportID)
	if err != nil {
		return model.ExportJob{}, err
	}
	return mapExportJob(job), nil
}

func mapExportJob(job postgres.ExportJob) model.ExportJob {
	return model.ExportJob{
		ExportID:     job.ExportID,
		TenantID:     job.TenantID,
		Status:       job.Status,
		RequestedAt:  job.RequestedAt,
		StartedAt:    job.StartedAt,
		FinishedAt:   job.FinishedAt,
		RangeStart:   job.RangeStart,
		RangeEnd:     job.RangeEnd,
		Format:       job.Format,
		ArtifactPtr:  job.ArtifactPtr,
		RootChain:    job.RootChainHash,
		Signature:    job.Signature,
		SigningKeyID: job.SigningKeyID,
		ErrorMessage: job.Error,
	}
}

func RootHash(prev string, chainHash string) string {
	input := fmt.Sprintf("%s\n%s", prev, chainHash)
	hash := sha256.Sum256([]byte(input))
	return "sha256:" + hex.EncodeToString(hash[:])
}

func ParseHashBytes(hash string) ([]byte, error) {
	const prefix = "sha256:"
	if len(hash) <= len(prefix) || hash[:len(prefix)] != prefix {
		return nil, fmt.Errorf("invalid hash format")
	}
	return hex.DecodeString(hash[len(prefix):])
}

func ManifestJSON(tenantID string, job postgres.ExportJob, eventCount int, firstSeq, lastSeq int64, rootHash, signature, signingKeyID string) ([]byte, error) {
	manifest := map[string]any{
		"tenant_id":       tenantID,
		"range_start":     job.RangeStart,
		"range_end":       job.RangeEnd,
		"generated_at":    time.Now().UTC(),
		"event_count":     eventCount,
		"first_seq":       firstSeq,
		"last_seq":        lastSeq,
		"root_chain_hash": rootHash,
		"signature":       signature,
		"algorithms": map[string]string{
			"hash":      "SHA-256",
			"signature": "Ed25519",
		},
		"signing_key_id": signingKeyID,
	}
	return json.MarshalIndent(manifest, "", "  ")
}

func SignRootHash(rootHash string, signingKey []byte) (string, error) {
	bytes, err := ParseHashBytes(rootHash)
	if err != nil {
		return "", err
	}
	return crypto.SignEd25519(bytes, signingKey)
}
