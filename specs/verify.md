# Event Verification

## Summary
Chronicler can verify an event by payload hash to confirm it exists and that its chain hash is
consistent with the stored ledger.

## Request
- **Endpoint:** `GET /v1/verify?payload_hash=sha256:<hex>`
- **Headers:**
  - `X-Tenant-ID` (optional; defaults to `DEFAULT_TENANT_ID`)

## Response
If the payload hash is not found:
```json
{"exists": false}
```

If found:
```json
{
  "exists": true,
  "valid": true,
  "event_id": "evt_...",
  "seq": 42,
  "received_at": "2026-01-05T12:34:56.456Z",
  "chain_hash": "sha256:..."
}
```

`valid` is true when the stored `chain_hash` equals
`sha256(payload_hash + "\n" + prev_chain_hash + "\n" + received_at)`.

## Failure modes
- `400 Bad Request` if `payload_hash` is missing.
- `500 Internal Server Error` if the lookup fails.

## Acceptance criteria
- Unknown payload hashes return `{"exists": false}`.
- Known payload hashes return `exists: true` and `valid: true` with the stored fields.

## How to test
- Automated: run `INTEGRATION_TESTS=1 go test ./internal/integration -run TestVerifyNotFound,TestIngestAndVerify`.
- Manual: ingest a batch, then call `/v1/verify` with the receipt `payload_hash`.
