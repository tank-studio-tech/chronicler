package model

import "time"

type Receipt struct {
	EventID     string    `json:"event_id"`
	Seq         int64     `json:"seq"`
	ReceivedAt  time.Time `json:"received_at"`
	PayloadHash string    `json:"payload_hash"`
	ChainHash   string    `json:"chain_hash"`
}

type VerifyResponse struct {
	Exists     bool      `json:"exists"`
	Valid      bool      `json:"valid,omitempty"`
	EventID    string    `json:"event_id,omitempty"`
	Seq        int64     `json:"seq,omitempty"`
	ReceivedAt time.Time `json:"received_at,omitempty"`
	ChainHash  string    `json:"chain_hash,omitempty"`
}

type ExportJob struct {
	ExportID     string     `json:"export_id"`
	TenantID     string     `json:"tenant_id"`
	Status       string     `json:"status"`
	RequestedAt  time.Time  `json:"requested_at"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	RangeStart   time.Time  `json:"range_start"`
	RangeEnd     time.Time  `json:"range_end"`
	Format       string     `json:"format"`
	ArtifactPtr  *string    `json:"artifact_ptr,omitempty"`
	RootChain    *string    `json:"root_chain_hash,omitempty"`
	Signature    *string    `json:"signature,omitempty"`
	SigningKeyID *string    `json:"signing_key_id,omitempty"`
	ErrorMessage *string    `json:"error,omitempty"`
}

type ExportRequest struct {
	RangeStart time.Time `json:"range_start"`
	RangeEnd   time.Time `json:"range_end"`
	Format     string    `json:"format"`
}

type BatchRequest struct {
	Events []map[string]any `json:"events"`
}

type SigningKey struct {
	KeyID     string `json:"key_id"`
	Algorithm string `json:"algorithm"`
	Encoding  string `json:"encoding"`
	PublicKey string `json:"public_key"`
}
