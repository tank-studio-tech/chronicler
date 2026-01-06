package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/go-chi/chi/v5"

	"notaris-api/internal/auth"
	appconfig "notaris-api/internal/config"
	apihttp "notaris-api/internal/http"
	"notaris-api/internal/service"
	"notaris-api/internal/storage/objectstore"
	"notaris-api/internal/storage/postgres"
)

func main() {
	ctx := context.Background()
	cfg, err := appconfig.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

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

	if err := store.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	ingestService := service.NewIngestService(cfg, store, objects)
	verifyService := service.NewVerifyService(store)
	exportService := service.NewExportService(cfg, store)
	idempotencyService := service.NewIdempotencyService(store, ingestService, cfg.IdempotencyTTL)

	handler := apihttp.Handler{
		Ingest:      ingestService,
		Verify:      verifyService,
		Export:      exportService,
		Idempotency: idempotencyService,
		Limiter:     apihttp.NewRateLimiter(cfg.RateLimitPerMinute),
	}

	router := apihttp.NewRouter(handler)
	root := chi.NewRouter()
	root.Use(auth.Middleware(store))
	root.Mount("/", router)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("api listening on %s", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func configaws(cfg appconfig.Config) (aws.Config, error) {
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
