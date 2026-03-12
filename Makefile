.PHONY: up migrate test lint keys test-integration test-integration-export test-all test-emitter lint-emitter

TEST_DATABASE_URL ?= postgres://chronicler:chronicler@localhost:5432/chronicler?sslmode=disable
TEST_S3_ENDPOINT ?= http://localhost:9000
MIGRATION_FILE ?= migrations/v0.1.0.sql

up:
	docker-compose up --build

bucket:
	docker-compose run --rm minio-mc

migrate:
	docker-compose run --rm api /app/chronicler migrate --file /app/$(MIGRATION_FILE)

test:
	go test ./...

lint:
	go vet ./...

test-emitter:
	cd emitters/github-webhook && go test ./...

lint-emitter:
	cd emitters/github-webhook && go vet ./...

test-all: test lint test-integration test-integration-export test-emitter lint-emitter

test-integration:
	INTEGRATION_TESTS=1 TEST_DATABASE_URL=$(TEST_DATABASE_URL) TEST_S3_ENDPOINT=$(TEST_S3_ENDPOINT) go test ./internal/integration

test-integration-export:
	INTEGRATION_TESTS=1 TEST_DATABASE_URL=$(TEST_DATABASE_URL) TEST_S3_ENDPOINT=$(TEST_S3_ENDPOINT) go test ./internal/jobs -run TestExportJobWritesArtifacts

keys:
	@echo "MASTER_KEY_B64:"
	@openssl rand -base64 32
	@echo "EXPORT_SIGNING_KEY_B64:"
	@tmp_key=$$(mktemp); tmp_seed=$$(mktemp); tmp_pub=$$(mktemp); \
		openssl genpkey -algorithm ed25519 -out $$tmp_key >/dev/null 2>&1; \
		openssl pkey -in $$tmp_key -outform DER | tail -c 32 > $$tmp_seed; \
		openssl pkey -in $$tmp_key -pubout -outform DER | tail -c 32 > $$tmp_pub; \
		cat $$tmp_seed $$tmp_pub | base64; \
		rm -f $$tmp_key $$tmp_seed $$tmp_pub
