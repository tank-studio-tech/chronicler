# Chronicler

Audit-grade event logging API (v0.1) for ingesting, verifying, and exporting immutable audit events.

License: Business Source License 1.1 (BSL).
Production use is permitted. Offering Chronicler as a hosted service requires a commercial license.

## What Chronicler is / is not

**Chronicler is:**
- An append-only audit ledger per tenant with receipts and verification.
- A system for signed, deterministic exports of ledger events.

**Chronicler is not:**
- A SIEM, log search UI, or analytics platform.
- A policy engine or compliance automation tool.
- A hosted service with built-in auth beyond header-based tenancy.

## API examples

### Ingest batch

```bash
curl -X POST http://localhost:8080/v1/events:batch \
  -H "Idempotency-Key: 550e8400-e29b-41d4-a716-446655440000" \
  -H "Content-Type: application/json" \
  -d '{"events":[{"event_type":"deploy","occurred_at":"2026-01-05T12:34:56.123Z","actor":{"type":"user","id":"u_123"},"subject":{"type":"service","id":"svc_1"},"metadata":{"env":"prod"}}]}'
```

Response:

```json
{
  "receipts": [
    {
      "event_id": "evt_01J7Q9X7Y3G0N7Q6KW9SZV6C6P",
      "seq": 1,
      "received_at": "2026-01-05T12:34:56.456Z",
      "payload_hash": "sha256:<hex>",
      "chain_hash": "sha256:<hex>"
    }
  ]
}
```

### Verify by payload hash

```bash
curl "http://localhost:8080/v1/verify?payload_hash=sha256:<hex>" \
  -H "X-Tenant-ID: default"
```

### Export job

```bash
curl -X POST http://localhost:8080/v1/exports \
  -H "Content-Type: application/json" \
  -d '{"range_start":"2026-01-01T00:00:00Z","range_end":"2026-03-31T23:59:59Z","format":"jsonl.gz"}'
```

```bash
curl http://localhost:8080/v1/exports/<export_id> \
  -H "X-Tenant-ID: default"
```

## Receipts & hashing

- `payload_hash` is `sha256:<hex>` over canonical JSON bytes (lexicographically sorted keys).
- `chain_hash` is `sha256(payload_hash + "\n" + prev_chain_hash + "\n" + received_at)` per tenant.

## Local quickstart

```bash
cp .env.example .env
# Replace MASTER_KEY_B64 + EXPORT_SIGNING_KEY_B64 with real values.
make up
make migrate
```

The API listens on `http://localhost:8080`.

Generate keys for `.env` (required by the API). This is just a convenience helper; you can use any method you prefer as long as the values meet the requirements below.

```bash
make keys
```

Key requirements:
- `MASTER_KEY_B64`: base64-encoded 32-byte key.
- `EXPORT_SIGNING_KEY_B64`: base64-encoded 64-byte Ed25519 private key (seed + public key).
  
- Optional manual rotation:
  - `EXPORT_SIGNING_KEYS_B64`: `key_id:base64` pairs for one or more keys.
  - `EXPORT_SIGNING_ACTIVE_KID`: key ID to use for new exports.
  - `EXPORT_SIGNING_KEY_ID`: key ID when using `EXPORT_SIGNING_KEY_B64` (default `v0.1`).

Chronicler runs without API keys. Each request is associated with the tenant from `DEFAULT_TENANT_ID`
(or an explicit `X-Tenant-ID` header), and the tenant record is created automatically if it does not exist.

## Observability

Chronicler emits request logs (always on, includes a `request_id`) and can export traces via OpenTelemetry (OTLP/HTTP).
Tracing is off by default; to enable it, configure:

```bash
OTEL_ENABLED=true
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_SERVICE_NAME=chronicler
OTEL_SERVICE_VERSION=dev
```

## Example integration (GitHub Action)

```yaml
name: Notify Chronicler
on:
  workflow_dispatch:

jobs:
  audit:
    runs-on: ubuntu-latest
    steps:
      - name: Post audit event
        env:
          CHRONICLER_URL: ${{ secrets.CHRONICLER_URL }}
        run: |
          curl -X POST "$CHRONICLER_URL/v1/events:batch" \
            -H "X-Tenant-ID: default" \
            -H "Idempotency-Key: $GITHUB_RUN_ID" \
            -H "Content-Type: application/json" \
            -d '{"events":[{"event_type":"deploy_approval","occurred_at":"'"$(date -u +%FT%TZ)"'","actor":{"type":"github","id":"'"$GITHUB_ACTOR"'"},"subject":{"type":"workflow","id":"'"$GITHUB_WORKFLOW"'"},"metadata":{"run_id":"'"$GITHUB_RUN_ID"'"}}]}'
```

## Development tasks

```bash
make up
make migrate
make test
```

Integration tests (requires Postgres + MinIO running):

```bash
INTEGRATION_TESTS=1 go test ./internal/integration
INTEGRATION_TESTS=1 go test ./internal/jobs -run TestExportJobWritesArtifacts
```

If your `.env` uses Docker service hostnames (like `postgres`/`minio`), set overrides for local runs:

```bash
TEST_DATABASE_URL=postgres://chronicler:chronicler@localhost:5432/chronicler?sslmode=disable \
TEST_S3_ENDPOINT=http://localhost:9000 \
INTEGRATION_TESTS=1 go test ./internal/integration
```

## Kubernetes deployment (kustomize)

The manifests in `deploy/k8s` assume you provide external Postgres and S3-compatible storage
(for example, RDS and MinIO). Update the `ConfigMap` and `Secret` with your real connection
details before applying.

```bash
kubectl apply -k deploy/k8s
```

Sample secret values (edit `deploy/k8s/secret.yaml`):

```yaml
stringData:
  MASTER_KEY_B64: "<base64-key>"
  EXPORT_SIGNING_KEY_B64: "<base64-key>"
  DATABASE_URL: "postgres://chronicler:<password>@<host>:5432/chronicler?sslmode=require"
  S3_ACCESS_KEY_ID: "<access-key>"
  S3_SECRET_ACCESS_KEY: "<secret-key>"
```

Sample config values (edit `deploy/k8s/configmap.yaml`):

```yaml
data:
  S3_ENDPOINT: "https://s3.<region>.amazonaws.com"
  S3_BUCKET: "chronicler"
  DEFAULT_TENANT_ID: "default"
```
