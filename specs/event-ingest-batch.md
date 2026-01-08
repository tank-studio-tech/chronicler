# Spec: Event Ingest (Batch)

## Summary
Chronicler ingests batches of audit events via `POST /v1/events:batch` and returns receipts with
sequence numbers and hashes for each event.

## Goals
- Accept batches of audit events and return receipts for each event.
- Ensure deterministic hashing and sequencing per tenant.

## API / Interfaces
### Request
- **Endpoint:** `POST /v1/events:batch`
- **Headers:**
  - `Idempotency-Key` (required)
  - `X-Source-System` (optional)
  - `X-Tenant-ID` (optional; defaults to `DEFAULT_TENANT_ID`)
- **Body:** JSON object with `events`, an array of event payloads.

Example body:
```json
{
  "events": [
    {
      "event_type": "deploy",
      "occurred_at": "2026-01-05T12:34:56.123Z",
      "actor": {"type": "user", "id": "u_123"},
      "subject": {"type": "service", "id": "svc_1"},
      "metadata": {"env": "prod"}
    }
  ]
}
```

### Response
- **Status:** `200 OK`
- **Body:** `{ "receipts": [ ... ] }`

Receipt fields:
- `event_id`
- `seq`
- `received_at`
- `payload_hash`
- `chain_hash`

## Behavior
- Batches larger than `MAX_BATCH_SIZE` are rejected.
- Request bodies larger than an HTTP size limit derived from `MAX_BATCH_SIZE` and
  `MAX_PAYLOAD_BYTES` are rejected.
- Each event payload is serialized to canonical JSON with lexicographically sorted keys.
- `payload_hash` is computed as `sha256:<hex>` over the canonical JSON bytes.
- Events are assigned IDs in the form `evt_<ULID>`.
- Events are sequenced per tenant. Each entry stores:
  - `seq`: monotonically increasing per tenant
  - `received_at`: current UTC time
  - `prev_chain_hash`: previous entry's `chain_hash` (nullable for the first entry)
  - `chain_hash`: `sha256(payload_hash + "\n" + prev_chain_hash + "\n" + received_at)`
- Payloads are encrypted and written to object storage at
  `payloads/<tenant_id>/<event_id>.json`.
- The optional `X-Source-System` header is stored alongside the entry.

## Data / Storage
- Encrypted payloads are stored under `payloads/<tenant_id>/<event_id>.json`.
- Ledger entries store `seq`, timestamps, payload hash, chain hash, and source system.
- `ledger_events` is append-only; database triggers reject `UPDATE` or `DELETE` mutations while
  `tenant_cursors` remains mutable for sequencing.

## Config
- `MAX_BATCH_SIZE` limits the number of events per batch.
- `MAX_PAYLOAD_BYTES` limits the payload size per event.

## Failure modes
- `400 Bad Request` when:
  - `Idempotency-Key` is missing
  - JSON is invalid or contains unknown fields
  - batch size exceeds the limit
- `413 Payload Too Large` when:
  - request body exceeds the HTTP size limit
  - payload size exceeds the limit
- `503 Service Unavailable` if the idempotency layer is unavailable.
- `500 Internal Server Error` for unexpected ingest failures.

## Acceptance criteria
- A valid batch returns `200 OK` with receipts containing `event_id`, `seq`, `received_at`, `payload_hash`, and `chain_hash`.
- Payloads are written to object storage at `payloads/<tenant_id>/<event_id>.json`.
- Batches above `MAX_BATCH_SIZE` are rejected with `400`.
- Payloads above `MAX_PAYLOAD_BYTES` or requests above the HTTP size limit return `413`.

## How to test
- Automated: run `INTEGRATION_TESTS=1 go test ./internal/integration -run TestIngestAndVerify`.
- Manual: send the example request in the README and confirm the response includes receipts.
