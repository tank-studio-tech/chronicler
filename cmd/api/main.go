package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	appconfig "chronicler/internal/config"
	apihttp "chronicler/internal/http"
	"chronicler/internal/observability"
	"chronicler/internal/service"
	"chronicler/internal/storage/objectstore"
	"chronicler/internal/storage/postgres"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(context.Background(), os.Args[2:]); err != nil {
			log.Fatalf("migrate: %v", err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	cfg, err := appconfig.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	shutdown, err := observability.Setup(ctx, observability.Config{
		Enabled:        cfg.OtelEnabled,
		ServiceName:    cfg.OtelServiceName,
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
	signingKeyService := service.NewSigningKeyService(cfg)

	handler := apihttp.Handler{
		Ingest:          ingestService,
		Verify:          verifyService,
		Export:          exportService,
		Keys:            signingKeyService,
		Idempotency:     idempotencyService,
		DB:              store,
		ObjectStore:     objects,
		MaxBatchSize:    cfg.MaxBatchSize,
		MaxPayloadBytes: cfg.MaxPayloadBytes,
	}

	router := apihttp.NewRouter(handler, apihttp.TenantMiddleware(store, cfg.DefaultTenantID))
	root := chi.NewRouter()
	root.Mount("/", router)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           otelhttp.NewHandler(root, "http"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("api listening on %s", cfg.HTTPAddr)
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	var serverErr error
	select {
	case serverErr = <-errCh:
		if serverErr != nil && serverErr != http.ErrServerClosed {
			log.Fatalf("server: %v", serverErr)
		}
	case <-ctx.Done():
		log.Printf("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown: %v", err)
	}
	store.Close()
	if serverErr == nil {
		serverErr = <-errCh
	}
	if serverErr != nil && serverErr != http.ErrServerClosed {
		log.Printf("server stopped: %v", serverErr)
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
