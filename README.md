# Chronicler

**Audit-grade, append-only event ledger** for recording, verifying, and exporting immutable audit evidence.

Chronicler is designed for teams that need **provable integrity** of operational events
(e.g. deployments, approvals, access changes) without turning logs into a product.

---

## License

Chronicler is licensed under the **Business Source License 1.1 (BSL)**.

* Production use is permitted.
* Offering Chronicler as a hosted or managed service requires a commercial license.

See [`LICENSE`](./LICENSE) for details.

---

## What Chronicler Is (and Is Not)

### Chronicler **is**

* An **append-only audit ledger** scoped per tenant.
* A system that issues **receipts** for ingested events.
* A system for **verifiable, deterministic, signed exports** of audit data.
* A building block for SOC2 / ISO / internal audit evidence pipelines.

### Chronicler **is not**

* A SIEM, log search engine, or analytics platform.
* A policy engine or compliance automation tool.
* A hosted service with built-in authentication, authorization, or rate limiting.
* A replacement for your existing logging or monitoring stack.

Security controls such as authentication, authorization, and rate limiting are **explicitly expected to be enforced by infrastructure** (API gateway, ingress, service mesh, etc.).

---

## Core Concepts

### Immutability

Events are **append-only**. Once accepted, they cannot be modified or deleted.

### Receipts

Each ingested event returns a receipt containing:

* a monotonically increasing sequence number
* a payload hash
* a chain hash linking it to previous events

### Verification

Events can be verified later using their payload hash to prove they were:

* received
* ordered
* not tampered with

### Deterministic Exports

Exports are:

* ordered deterministically
* signed
* reproducible byte-for-byte for the same tenant and time range

---

## API Overview

### Ingest a Batch of Events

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

### Verify an Event

```bash
curl "http://localhost:8080/v1/verify?payload_hash=sha256:<hex>" \
  -H "X-Tenant-ID: default"
```

### Create and Fetch an Export

```bash
curl -X POST http://localhost:8080/v1/exports \
  -H "Content-Type: application/json" \
  -d '{"range_start":"2026-01-01T00:00:00Z","range_end":"2026-03-31T23:59:59Z","format":"jsonl.gz"}'
```

```bash
curl http://localhost:8080/v1/exports/<export_id> \
  -H "X-Tenant-ID: default"
```

---

### Example Integration with GitHub Actions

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

---

## Hashing & Integrity Model

* `payload_hash`
  `sha256` over canonical JSON bytes (lexicographically sorted keys).

* `chain_hash`
  `sha256(payload_hash + "\n" + prev_chain_hash + "\n" + received_at)`
  evaluated per tenant.

This creates a tamper-evident chain of events.

---

## Tenancy & Security Boundaries

Chronicler does **not** implement API authentication or rate limiting.

* Tenancy is identified via `X-Tenant-ID` (or `DEFAULT_TENANT_ID`).
* Tenant records are created automatically if they do not exist.

Access control, identity, and rate limiting **must be enforced externally**
(e.g. ingress, gateway, service mesh).

This design enables safe self-hosting across environments.

---

## Observability

* Request logging is always enabled and includes a `request_id`.
* OpenTelemetry tracing is supported (disabled by default).

Enable tracing:

```bash
OTEL_ENABLED=true
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_SERVICE_NAME=chronicler
OTEL_SERVICE_VERSION=dev
```

No payloads or PII are emitted via logs, traces, or metrics.

---

## Quickstart (Local)

```bash
cp .env.example .env
make up
make bucket
make migrate
```

The API listens on `http://localhost:8080`.
If your Docker Compose project name differs or you use a non-default bucket,
update `S3_BUCKET` in `.env` before running `make bucket`.

Configuration details, required secrets, and external dependency expectations
are documented in [`docs/configuration.md`](./docs/configuration.md).

## Database & Migrations

Chronicler ships a schema snapshot at `db/schema.sql` and one migration file per
release tag in `migrations/vX.Y.Z.sql`. Use the schema snapshot for fresh
installs and apply migrations sequentially for upgrades. See
[`docs/runbook.md`](./docs/runbook.md) for operator procedures.

### Keys

Generate keys using the helper:

```bash
make keys
```

Required keys:

* `MASTER_KEY_B64`: base64-encoded 32-byte encryption key.
* `EXPORT_SIGNING_KEY_B64`: base64-encoded Ed25519 private key (64 bytes).

Optional manual rotation:

* `EXPORT_SIGNING_KEYS_B64`: `key_id:base64` pairs.
* `EXPORT_SIGNING_ACTIVE_KID`: key used for new exports.
* `EXPORT_SIGNING_KEY_ID`: key ID when using a single signing key (default: `v0.1`).

---

## Releases

Releases are cut from git tags, with images and database artifacts published per
tag. See [`docs/runbook.md`](./docs/runbook.md) for the release procedure and
required assets.

---

## Development & Contributing

Chronicler follows **Spec-Driven Development**.

* `/specs` defines current system behavior.
* Specs must be updated before or alongside code changes.
* If code and spec diverge, update the spec first.

Common tasks:

```bash
make up
make migrate
make test
```

Integration tests:

```bash
INTEGRATION_TESTS=1 go test ./internal/integration
```

See [`AGENTS.md`](./AGENTS.md) and [`CONTRIBUTING.md`](./CONTRIBUTING.md) for details.
