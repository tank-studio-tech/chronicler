# Spec: Ingest Idempotency

## Summary
Ingest requests are idempotent per tenant by `Idempotency-Key`. Replays return the original
receipts rather than writing new ledger entries.

## Goals
- Ensure replayed ingest requests return identical receipts.
- Prevent duplicate ledger entries for repeated submissions.

## API / Interfaces
- **Header:** `Idempotency-Key` (required on ingest endpoints).

## Behavior
- The idempotency key is scoped to a tenant.
- When a key is first seen, the ingest response is serialized and stored.
- On subsequent requests with the same key (within the configured TTL), the stored response
  is returned directly.
- Idempotency records expire after `IDEMPOTENCY_TTL`.

## Config
- `IDEMPOTENCY_TTL` controls how long stored responses are retained.

## Failure modes
- `400 Bad Request` if `Idempotency-Key` is missing.
- `500 Internal Server Error` if the idempotency record cannot be stored or retrieved.

## Acceptance criteria
- Replaying the same `Idempotency-Key` returns identical receipts.
- Replays do not create duplicate ledger entries.

## How to test
- Automated: run `INTEGRATION_TESTS=1 go test ./internal/integration -run TestIdempotencyReturnsSameReceipts`.
- Manual: POST the same batch twice with the same `Idempotency-Key` and compare receipts.
