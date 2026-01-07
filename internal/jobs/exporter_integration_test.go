package jobs

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/oklog/ulid/v2"

	"chronicler/internal/config"
	"chronicler/internal/model"
	"chronicler/internal/service"
	"chronicler/internal/storage/objectstore"
	"chronicler/internal/storage/postgres"
)

func TestExportJobWritesArtifacts(t *testing.T) {
	if os.Getenv("INTEGRATION_TESTS") == "" {
		t.Skip("set INTEGRATION_TESTS=1 to run integration tests")
	}
	ensureKeysForWorker(t)
	cfg := loadConfigForWorker(t)

	store, err := postgres.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	defer store.Close()
	ensureExportSchema(t, store)

	s3Client := newS3ClientForWorker(t, cfg)
	ensureBucketForWorker(t, s3Client, cfg.S3Bucket)
	objects := objectstore.New(s3Client, cfg.S3Bucket)

	tenantID := "test_" + ulid.Make().String()
	if err := store.EnsureTenant(context.Background(), tenantID); err != nil {
		t.Fatalf("ensure tenant: %v", err)
	}

	ingest := service.NewIngestService(cfg, store, objects)
	batch := model.BatchRequest{
		Events: []map[string]any{
			{"event_type": "export_test", "metadata": map[string]any{"run": "1"}},
		},
	}
	if _, err := ingest.IngestBatch(context.Background(), tenantID, nil, batch); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	start, end := nowRange()
	job := postgres.ExportJob{
		ExportID:    "exp_" + ulid.Make().String(),
		TenantID:    tenantID,
		Status:      "queued",
		RequestedAt: time.Now().UTC(),
		RangeStart:  start,
		RangeEnd:    end,
		Format:      "jsonl.gz",
	}
	if err := store.CreateExportJob(context.Background(), job); err != nil {
		t.Fatalf("create job: %v", err)
	}

	exporter := NewExporter(cfg, store, objects)
	if err := exporter.processJob(context.Background(), job); err != nil {
		t.Fatalf("process job: %v", err)
	}

	updated, err := store.GetExportJob(context.Background(), tenantID, job.ExportID)
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if updated.Status != "done" || updated.ArtifactPtr == nil || updated.RootChainHash == nil {
		t.Fatalf("unexpected job status: %+v", updated)
	}

	eventsKey := "exports/" + tenantID + "/" + job.ExportID + "/events.jsonl.gz"
	resp, err := s3Client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: &cfg.S3Bucket,
		Key:    &eventsKey,
	})
	if err != nil {
		t.Fatalf("get events object: %v", err)
	}
	defer resp.Body.Close()

	var compressed bytes.Buffer
	if _, err := io.Copy(&compressed, resp.Body); err != nil {
		t.Fatalf("read events object: %v", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed.Bytes()))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer reader.Close()

	payload, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read gzip payload: %v", err)
	}
	if !strings.Contains(string(payload), "\"event_id\"") {
		t.Fatalf("expected event_id in export payload")
	}
}

func ensureKeysForWorker(t *testing.T) {
	t.Helper()
	if os.Getenv("MASTER_KEY_B64") == "" {
		os.Setenv("MASTER_KEY_B64", randomB64ForWorker(t, 32))
	}
	if os.Getenv("EXPORT_SIGNING_KEY_B64") == "" {
		os.Setenv("EXPORT_SIGNING_KEY_B64", randomB64ForWorker(t, 64))
	}
}

func ensureExportSchema(t *testing.T, store *postgres.Store) {
	t.Helper()
	tx, err := store.BeginTx(context.Background())
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	if _, err := tx.Exec(context.Background(), `
		ALTER TABLE export_jobs
		ADD COLUMN IF NOT EXISTS signing_key_id TEXT NULL
	`); err != nil {
		t.Fatalf("add signing_key_id: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit schema: %v", err)
	}
}

func randomB64ForWorker(t *testing.T, size int) string {
	t.Helper()
	raw := make([]byte, size)
	for i := range raw {
		raw[i] = byte(i*17 + 3)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func loadConfigForWorker(t *testing.T) config.Config {
	t.Helper()
	loadDotEnvForWorker(t)
	applyTestOverridesForWorker(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return cfg
}

func newS3ClientForWorker(t *testing.T, cfg config.Config) *s3.Client {
	t.Helper()
	resolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...any) (aws.Endpoint, error) {
		if cfg.S3Endpoint != "" {
			return aws.Endpoint{URL: cfg.S3Endpoint, SigningRegion: cfg.S3Region}, nil
		}
		return aws.Endpoint{}, &aws.EndpointNotFoundError{}
	})

	options := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.S3Region),
		awsconfig.WithEndpointResolverWithOptions(resolver),
	}
	if cfg.S3AccessKeyID != "" && cfg.S3SecretAccessKey != "" {
		options = append(options, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.S3AccessKeyID, cfg.S3SecretAccessKey, ""),
		))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), options...)
	if err != nil {
		t.Fatalf("aws config: %v", err)
	}
	return s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.UsePathStyle = true
	})
}

func ensureBucketForWorker(t *testing.T, client *s3.Client, bucket string) {
	t.Helper()
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: &bucket,
	})
	if err != nil {
		var alreadyOwned *types.BucketAlreadyOwnedByYou
		if !errorsForWorker(err, &alreadyOwned) {
			var alreadyExists *types.BucketAlreadyExists
			if !errorsForWorker(err, &alreadyExists) {
				t.Fatalf("create bucket: %v", err)
			}
		}
	}
}

func errorsForWorker(err error, target interface{}) bool {
	return errors.As(err, target)
}

func nowRange() (time.Time, time.Time) {
	now := time.Now().UTC()
	return now.Add(-1 * time.Hour), now.Add(1 * time.Hour)
}

func applyTestOverridesForWorker(t *testing.T) {
	t.Helper()
	if value := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); value != "" {
		_ = os.Setenv("DATABASE_URL", value)
	}
	if value := strings.TrimSpace(os.Getenv("TEST_S3_ENDPOINT")); value != "" {
		_ = os.Setenv("S3_ENDPOINT", value)
	}
	if value := strings.TrimSpace(os.Getenv("TEST_S3_BUCKET")); value != "" {
		_ = os.Setenv("S3_BUCKET", value)
	}
	if value := strings.TrimSpace(os.Getenv("TEST_S3_ACCESS_KEY_ID")); value != "" {
		_ = os.Setenv("S3_ACCESS_KEY_ID", value)
	}
	if value := strings.TrimSpace(os.Getenv("TEST_S3_SECRET_ACCESS_KEY")); value != "" {
		_ = os.Setenv("S3_SECRET_ACCESS_KEY", value)
	}
}

func loadDotEnvForWorker(t *testing.T) {
	t.Helper()
	if os.Getenv("DATABASE_URL") != "" {
		return
	}
	path := findDotEnvForWorker(t)
	if path == "" {
		return
	}
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
}

func findDotEnvForWorker(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		path := wd + string(os.PathSeparator) + ".env"
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := wd + string(os.PathSeparator) + ".."
		next, err := filepath.Abs(parent)
		if err != nil || next == wd {
			return ""
		}
		wd = next
	}
}
