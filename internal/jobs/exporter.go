package jobs

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	gzipWriter := gzip.NewWriter(&buffer)
	defer gzipWriter.Close()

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
			line := map[string]any{
				"seq":             entry.Seq,
				"event_id":        entry.EventID,
				"received_at":     entry.ReceivedAt,
				"occurred_at":     entry.OccurredAt,
				"source_system":   entry.SourceSystem,
				"payload_hash":    entry.PayloadHash,
				"prev_chain_hash": entry.PrevChainHash,
				"chain_hash":      entry.ChainHash,
				"payload_ptr":     entry.PayloadPtr,
			}
			payload, err := json.Marshal(line)
			if err != nil {
				return err
			}
			if _, err := gzipWriter.Write(payload); err != nil {
				return err
			}
			if _, err := gzipWriter.Write([]byte("\n")); err != nil {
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

	manifestBytes, err := service.ManifestJSON(job.TenantID, job, eventCount, firstSeq, lastSeq, rootHash, signature)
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
