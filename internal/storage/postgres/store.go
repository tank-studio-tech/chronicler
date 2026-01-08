package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return s.pool.BeginTx(ctx, pgx.TxOptions{})
}

func (s *Store) EnsureTenant(ctx context.Context, tenantID string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO tenants (tenant_id, name)
		VALUES ($1, $1)
		ON CONFLICT (tenant_id) DO NOTHING
	`, tenantID)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO tenant_cursors (tenant_id, last_seq, last_chain_hash)
		VALUES ($1, 0, NULL)
		ON CONFLICT (tenant_id) DO NOTHING
	`, tenantID)
	return err
}

func (s *Store) GetIdempotencyResponse(ctx context.Context, tenantID, key string, ttl time.Duration) ([]byte, error) {
	var payload []byte
	cutoff := time.Now().Add(-ttl)
	err := s.pool.QueryRow(ctx, `
		SELECT response_json
		FROM idempotency_keys
		WHERE tenant_id = $1 AND key = $2 AND created_at >= $3
	`, tenantID, key, cutoff).Scan(&payload)
	return payload, err
}

func (s *Store) SaveIdempotencyResponse(ctx context.Context, tenantID, key string, response []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO idempotency_keys (tenant_id, key, response_json, created_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (tenant_id, key) DO UPDATE SET response_json = EXCLUDED.response_json
	`, tenantID, key, response)
	return err
}

type Cursor struct {
	LastSeq       int64
	LastChainHash *string
}

func (s *Store) GetCursorForUpdate(ctx context.Context, tx pgx.Tx, tenantID string) (Cursor, error) {
	var cursor Cursor
	err := tx.QueryRow(ctx, `
		SELECT last_seq, last_chain_hash
		FROM tenant_cursors
		WHERE tenant_id = $1
		FOR UPDATE
	`, tenantID).Scan(&cursor.LastSeq, &cursor.LastChainHash)
	return cursor, err
}

func (s *Store) UpdateCursor(ctx context.Context, tx pgx.Tx, tenantID string, seq int64, chainHash string) error {
	_, err := tx.Exec(ctx, `
		UPDATE tenant_cursors
		SET last_seq = $2, last_chain_hash = $3
		WHERE tenant_id = $1
	`, tenantID, seq, chainHash)
	return err
}

type LedgerEntry struct {
	TenantID      string
	Seq           int64
	EventID       string
	ReceivedAt    time.Time
	OccurredAt    *time.Time
	SourceSystem  *string
	PayloadHash   string
	PrevChainHash *string
	ChainHash     string
	PayloadPtr    string
	PayloadSize   int
}

func (s *Store) InsertLedgerEvent(ctx context.Context, tx pgx.Tx, entry LedgerEntry) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO ledger_events (
			tenant_id, seq, event_id, received_at, occurred_at, source_system,
			payload_hash, prev_chain_hash, chain_hash, payload_ptr, payload_size_bytes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, entry.TenantID, entry.Seq, entry.EventID, entry.ReceivedAt, entry.OccurredAt, entry.SourceSystem,
		entry.PayloadHash, entry.PrevChainHash, entry.ChainHash, entry.PayloadPtr, entry.PayloadSize)
	return err
}

func (s *Store) FindByPayloadHash(ctx context.Context, tenantID, payloadHash string) (LedgerEntry, error) {
	var entry LedgerEntry
	err := s.pool.QueryRow(ctx, `
		SELECT tenant_id, seq, event_id, received_at, occurred_at, source_system,
			payload_hash, prev_chain_hash, chain_hash, payload_ptr, payload_size_bytes
		FROM ledger_events
		WHERE tenant_id = $1 AND payload_hash = $2
		LIMIT 1
	`, tenantID, payloadHash).Scan(
		&entry.TenantID, &entry.Seq, &entry.EventID, &entry.ReceivedAt, &entry.OccurredAt, &entry.SourceSystem,
		&entry.PayloadHash, &entry.PrevChainHash, &entry.ChainHash, &entry.PayloadPtr, &entry.PayloadSize,
	)
	return entry, err
}

func (s *Store) CreateExportJob(ctx context.Context, job ExportJob) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO export_jobs (
			export_id, tenant_id, status, requested_at, range_start, range_end, format
		) VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, job.ExportID, job.TenantID, job.Status, job.RequestedAt, job.RangeStart, job.RangeEnd, job.Format)
	return err
}

func (s *Store) GetExportJob(ctx context.Context, tenantID, exportID string) (ExportJob, error) {
	var job ExportJob
	err := s.pool.QueryRow(ctx, `
		SELECT export_id, tenant_id, status, requested_at, started_at, finished_at, range_start, range_end, format,
			artifact_ptr, root_chain_hash, signature, signing_key_id, error
		FROM export_jobs
		WHERE tenant_id = $1 AND export_id = $2
	`, tenantID, exportID).Scan(
		&job.ExportID, &job.TenantID, &job.Status, &job.RequestedAt, &job.StartedAt, &job.FinishedAt,
		&job.RangeStart, &job.RangeEnd, &job.Format, &job.ArtifactPtr, &job.RootChainHash, &job.Signature, &job.SigningKeyID, &job.Error,
	)
	return job, err
}

type ExportJob struct {
	ExportID      string
	TenantID      string
	Status        string
	RequestedAt   time.Time
	StartedAt     *time.Time
	FinishedAt    *time.Time
	RangeStart    time.Time
	RangeEnd      time.Time
	Format        string
	ArtifactPtr   *string
	RootChainHash *string
	Signature     *string
	SigningKeyID  *string
	Error         *string
}

func (s *Store) ClaimNextExportJob(ctx context.Context) (ExportJob, error) {
	var job ExportJob
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return job, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	err = tx.QueryRow(ctx, `
		SELECT export_id, tenant_id, status, requested_at, started_at, finished_at, range_start, range_end, format,
			artifact_ptr, root_chain_hash, signature, signing_key_id, error
		FROM export_jobs
		WHERE status = 'queued'
		ORDER BY requested_at
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`).Scan(
		&job.ExportID, &job.TenantID, &job.Status, &job.RequestedAt, &job.StartedAt, &job.FinishedAt,
		&job.RangeStart, &job.RangeEnd, &job.Format, &job.ArtifactPtr, &job.RootChainHash, &job.Signature, &job.SigningKeyID, &job.Error,
	)
	if err != nil {
		_ = tx.Rollback(ctx)
		return job, err
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `
		UPDATE export_jobs
		SET status = 'running', started_at = $2
		WHERE export_id = $1
	`, job.ExportID, now)
	if err != nil {
		_ = tx.Rollback(ctx)
		return job, err
	}
	if err = tx.Commit(ctx); err != nil {
		return job, err
	}
	job.Status = "running"
	job.StartedAt = &now
	return job, nil
}

func (s *Store) UpdateExportJob(ctx context.Context, job ExportJob) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE export_jobs
		SET status = $2,
			started_at = $3,
			finished_at = $4,
			range_start = $5,
			range_end = $6,
			format = $7,
			artifact_ptr = $8,
			root_chain_hash = $9,
			signature = $10,
			signing_key_id = $11,
			error = $12
		WHERE export_id = $1
	`, job.ExportID, job.Status, job.StartedAt, job.FinishedAt, job.RangeStart, job.RangeEnd,
		job.Format, job.ArtifactPtr, job.RootChainHash, job.Signature, job.SigningKeyID, job.Error)
	return err
}

func (s *Store) ListEventsForExport(ctx context.Context, tenantID string, rangeStart, rangeEnd time.Time, afterSeq int64, limit int) ([]LedgerEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT tenant_id, seq, event_id, received_at, occurred_at, source_system,
			payload_hash, prev_chain_hash, chain_hash, payload_ptr, payload_size_bytes
		FROM ledger_events
		WHERE tenant_id = $1 AND received_at >= $2 AND received_at <= $3 AND seq > $4
		ORDER BY seq
		LIMIT $5
	`, tenantID, rangeStart, rangeEnd, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []LedgerEntry
	for rows.Next() {
		var entry LedgerEntry
		if err := rows.Scan(
			&entry.TenantID, &entry.Seq, &entry.EventID, &entry.ReceivedAt, &entry.OccurredAt, &entry.SourceSystem,
			&entry.PayloadHash, &entry.PrevChainHash, &entry.ChainHash, &entry.PayloadPtr, &entry.PayloadSize,
		); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) GetOrCreateTenantKey(ctx context.Context, tenantID string, masterKey []byte) ([]byte, error) {
	var wrapped []byte
	err := s.pool.QueryRow(ctx, `
		SELECT dek_wrapped
		FROM tenant_keys
		WHERE tenant_id = $1
	`, tenantID).Scan(&wrapped)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.createTenantKey(ctx, tenantID, masterKey)
		}
		return nil, err
	}
	return unwrapKey(masterKey, wrapped)
}

func (s *Store) createTenantKey(ctx context.Context, tenantID string, masterKey []byte) ([]byte, error) {
	_, wrapped, err := wrapKey(masterKey)
	if err != nil {
		return nil, err
	}
	var storedWrapped []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO tenant_keys (tenant_id, dek_wrapped, created_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (tenant_id) DO UPDATE
		SET dek_wrapped = tenant_keys.dek_wrapped
		RETURNING dek_wrapped
	`, tenantID, wrapped).Scan(&storedWrapped)
	if err != nil {
		return nil, err
	}
	return unwrapKey(masterKey, storedWrapped)
}
