package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"chronicler/internal/config"
	"chronicler/internal/jobs"
	"chronicler/internal/observability"
	"chronicler/internal/storage/objectstore"
	"chronicler/internal/storage/postgres"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	shutdown, err := observability.Setup(ctx, observability.Config{
		Enabled:        cfg.OtelEnabled,
		ServiceName:    cfg.OtelServiceName + "-worker",
		ServiceVersion: cfg.OtelServiceVersion,
		Environment:    cfg.Env,
		Endpoint:       cfg.OtelExporterEndpoint,
	})
	if err != nil {
		log.Fatalf("otel: %v", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(shutdownCtx); err != nil {
			log.Printf("otel shutdown: %v", err)
		}
	}()

	store, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer store.Close()

	awsCfg, err := configaws(cfg)
	if err != nil {
		log.Fatalf("s3 config: %v", err)
	}
	client := s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.UsePathStyle = true
	})
	objects := objectstore.New(client, cfg.S3Bucket)

	exporter := jobs.NewExporter(cfg, store, objects)
	if err := exporter.Run(ctx); err != nil {
		log.Fatalf("worker: %v", err)
	}
}

func configaws(cfg config.Config) (aws.Config, error) {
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
	return awsconfig.LoadDefaultConfig(context.Background(), options...)
}

func init() {
	if os.Getenv("AWS_EC2_METADATA_DISABLED") == "" {
		_ = os.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	}
}
