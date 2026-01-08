package jobs

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"

	"chronicler/internal/config"
	"chronicler/internal/crypto"
	"chronicler/internal/service"
	"chronicler/internal/storage/objectstore"
	"chronicler/internal/storage/postgres"
)

var workerTracer = otel.Tracer("chronicler/worker")

type Exporter struct {
	cfg     config.Config
	store   *postgres.Store
	objects *objectstore.Store
}

func NewExporter(cfg config.Config, store *postgres.Store, objects *objectstore.Store) *Exporter {
	return &Exporter{cfg: cfg, store: store, objects: objects}
}

func (e *Exporter) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		job, err := e.store.ClaimNextExportJob(ctx)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				time.Sleep(e.cfg.ExportWorkerSleep)
				continue
			}
			return err
		}

		log.Printf(
			"export_start tenant_id=%s export_id=%s range_start=%s range_end=%s",
			job.TenantID,
			job.ExportID,
			job.RangeStart.Format(time.RFC3339Nano),
			job.RangeEnd.Format(time.RFC3339Nano),
		)
		if err := e.processJob(ctx, job); err != nil {
			log.Printf("export_failed tenant_id=%s export_id=%s err=%v", job.TenantID, job.ExportID, err)
			message := err.Error()
			finished := time.Now().UTC()
			job.Status = "failed"
			job.FinishedAt = &finished
			job.Error = &message
			_ = e.store.UpdateExportJob(ctx, job)
		}
	}
}

func (e *Exporter) processJob(ctx context.Context, job postgres.ExportJob) (err error) {
	ctx, span := workerTracer.Start(ctx, "export.process")
	defer span.End()

	started := time.Now()
	var buffer bytes.Buffer
	gzipWriter := newDeterministicGzipWriter(&buffer)
	defer gzipWriter.Close()

	dek, err := e.store.GetOrCreateTenantKey(ctx, job.TenantID, e.cfg.MasterKey)
	if err != nil {
		return err
	}

	rootHash := ""
	var eventCount int
	var firstSeq int64
	var lastSeq int64
	var afterSeq int64

	for {
		entries, err := e.store.ListEventsForExport(ctx, job.TenantID, job.RangeStart, job.RangeEnd, afterSeq, e.cfg.ExportPageSize)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			break
		}
		for _, entry := range entries {
			payloadCanonical, err := e.loadPayloadCanonical(ctx, entry, dek)
			if err != nil {
				return err
			}
			if err := writeExportLine(gzipWriter, entry, payloadCanonical); err != nil {
				return err
			}

			rootHash = service.RootHash(rootHash, entry.ChainHash)
			eventCount++
			if firstSeq == 0 {
				firstSeq = entry.Seq
			}
			lastSeq = entry.Seq
			afterSeq = entry.Seq
		}
	}

	if rootHash == "" {
		rootHash = crypto.HashSHA256([]byte(""))
	}

	if err := gzipWriter.Close(); err != nil {
		return err
	}

	eventsKey := fmt.Sprintf("exports/%s/%s/events.jsonl.gz", job.TenantID, job.ExportID)
	_, eventsSpan := workerTracer.Start(ctx, "export.write.events")
	artifactPtr, err := e.objects.PutBytes(ctx, eventsKey, "application/gzip", buffer.Bytes())
	eventsSpan.End()
	if err != nil {
		return err
	}

	signature, err := service.SignRootHash(rootHash, e.cfg.ExportSigningKey)
	if err != nil {
		return err
	}

	manifestBytes, err := service.ManifestJSON(job.TenantID, job, eventCount, firstSeq, lastSeq, rootHash, signature, e.cfg.ExportSigningKeyID)
	if err != nil {
		return err
	}
	manifestKey := fmt.Sprintf("exports/%s/%s/manifest.json", job.TenantID, job.ExportID)
	_, manifestSpan := workerTracer.Start(ctx, "export.write.manifest")
	if _, err := e.objects.PutBytes(ctx, manifestKey, "application/json", manifestBytes); err != nil {
		manifestSpan.End()
		return err
	}
	manifestSpan.End()

	finished := time.Now().UTC()
	job.Status = "done"
	job.FinishedAt = &finished
	job.ArtifactPtr = &artifactPtr
	job.RootChainHash = &rootHash
	job.Signature = &signature
	job.SigningKeyID = &e.cfg.ExportSigningKeyID
	job.Error = nil
	if err := e.store.UpdateExportJob(ctx, job); err != nil {
		return err
	}
	log.Printf(
		"export_done tenant_id=%s export_id=%s event_count=%d duration=%s",
		job.TenantID,
		job.ExportID,
		eventCount,
		time.Since(started),
	)
	return nil
}

type exportLine struct {
	Seq              int64      `json:"seq"`
	EventID          string     `json:"event_id"`
	ReceivedAt       time.Time  `json:"received_at"`
	OccurredAt       *time.Time `json:"occurred_at"`
	SourceSystem     *string    `json:"source_system"`
	PayloadHash      string     `json:"payload_hash"`
	PayloadCanonical string     `json:"payload_canonical"`
	PrevChainHash    *string    `json:"prev_chain_hash"`
	ChainHash        string     `json:"chain_hash"`
	PayloadPtr       string     `json:"payload_ptr"`
}

func writeExportLine(w io.Writer, entry postgres.LedgerEntry, payloadCanonical string) error {
	line := exportLine{
		Seq:              entry.Seq,
		EventID:          entry.EventID,
		ReceivedAt:       entry.ReceivedAt,
		OccurredAt:       entry.OccurredAt,
		SourceSystem:     entry.SourceSystem,
		PayloadHash:      entry.PayloadHash,
		PayloadCanonical: payloadCanonical,
		PrevChainHash:    entry.PrevChainHash,
		ChainHash:        entry.ChainHash,
		PayloadPtr:       entry.PayloadPtr,
	}
	payload, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if _, err := w.Write(payload); err != nil {
		return err
	}
	if _, err := w.Write([]byte("\n")); err != nil {
		return err
	}
	return nil
}

func (e *Exporter) loadPayloadCanonical(ctx context.Context, entry postgres.LedgerEntry, dek []byte) (string, error) {
	key, err := e.objectKeyFromPtr(entry.PayloadPtr)
	if err != nil {
		return "", err
	}
	encryptedBytes, err := e.objects.GetBytes(ctx, key)
	if err != nil {
		return "", err
	}
	encrypted, err := crypto.UnmarshalEncryptedPayload(encryptedBytes)
	if err != nil {
		return "", err
	}
	plaintext, err := crypto.DecryptPayload(encrypted, dek)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func (e *Exporter) objectKeyFromPtr(ptr string) (string, error) {
	parsed, err := url.Parse(ptr)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "s3" {
		return "", fmt.Errorf("unsupported payload ptr scheme: %s", parsed.Scheme)
	}
	if parsed.Host != "" && parsed.Host != e.objects.Bucket() {
		return "", fmt.Errorf("payload ptr bucket mismatch: %s", parsed.Host)
	}
	key := strings.TrimPrefix(parsed.Path, "/")
	if key == "" {
		return "", errors.New("payload ptr missing object key")
	}
	return key, nil
}

func newDeterministicGzipWriter(writer io.Writer) *gzip.Writer {
	gzipWriter := gzip.NewWriter(writer)
	gzipWriter.Header.ModTime = time.Unix(0, 0).UTC()
	gzipWriter.Header.OS = 255
	return gzipWriter
}
