package integration

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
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

	"chronicler/internal/config"
)

func requireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("INTEGRATION_TESTS") == "" {
		t.Skip("set INTEGRATION_TESTS=1 to run integration tests")
	}
}

func loadConfig(t *testing.T) config.Config {
	t.Helper()
	loadDotEnv(t)
	applyTestOverrides(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return cfg
}

func ensureKeys(t *testing.T) {
	t.Helper()
	if os.Getenv("MASTER_KEY_B64") == "" {
		os.Setenv("MASTER_KEY_B64", randomB64(t, 32))
	}
	if os.Getenv("EXPORT_SIGNING_KEY_B64") == "" {
		os.Setenv("EXPORT_SIGNING_KEY_B64", randomB64(t, 64))
	}
}

func randomB64(t *testing.T, size int) string {
	t.Helper()
	raw := make([]byte, size)
	for i := range raw {
		raw[i] = byte(i*31 + 7)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func newS3Client(t *testing.T, cfg config.Config) *s3.Client {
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

func ensureBucket(t *testing.T, client *s3.Client, bucket string) {
	t.Helper()
	_, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: &bucket,
	})
	if err != nil {
		var alreadyOwned *types.BucketAlreadyOwnedByYou
		if !errors.As(err, &alreadyOwned) {
			var alreadyExists *types.BucketAlreadyExists
			if !errors.As(err, &alreadyExists) {
				t.Fatalf("create bucket: %v", err)
			}
		}
	}
}

func nowRange() (time.Time, time.Time) {
	now := time.Now().UTC()
	return now.Add(-1 * time.Hour), now.Add(1 * time.Hour)
}

func applyTestOverrides(t *testing.T) {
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

func loadDotEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("DATABASE_URL") != "" {
		return
	}
	path := findDotEnv(t)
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

func findDotEnv(t *testing.T) string {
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
