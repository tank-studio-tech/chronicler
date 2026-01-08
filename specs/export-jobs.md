# Spec: Export Jobs

## Summary
Chronicler supports asynchronous exports of ledger entries over a time range. Clients create an
export job via the API and poll for completion.

## Goals
- Provide deterministic, signed exports of ledger entries by time range.
- Allow clients to poll job status until completion or failure.

## API / Interfaces
### Create export
- **Endpoint:** `POST /v1/exports`
- **Headers:**
  - `X-Tenant-ID` (optional; defaults to `DEFAULT_TENANT_ID`)
- **Body:**
```json
{
  "range_start": "2026-01-01T00:00:00Z",
  "range_end": "2026-03-31T23:59:59Z",
  "format": "jsonl.gz"
}
```

**Response**
- **Status:** `202 Accepted`
- **Body:**
```json
{ "export_id": "exp_...", "status": "queued" }
```

### Get export status
- **Endpoint:** `GET /v1/exports/{export_id}`
- **Headers:**
  - `X-Tenant-ID` (optional; defaults to `DEFAULT_TENANT_ID`)

**Response**
- **Status:** `200 OK` when found, `404 Not Found` if the export ID is unknown.
- **Body:**
```json
{
  "export_id": "exp_...",
  "tenant_id": "default",
  "status": "done",
  "requested_at": "2026-01-05T12:00:00Z",
  "started_at": "2026-01-05T12:00:01Z",
  "finished_at": "2026-01-05T12:00:10Z",
  "range_start": "2026-01-01T00:00:00Z",
  "range_end": "2026-03-31T23:59:59Z",
  "format": "jsonl.gz",
  "artifact_ptr": "s3://...",
  "root_chain_hash": "sha256:...",
  "signature": "...",
  "signing_key_id": "key-2024-01",
  "error": null
}
```

### Get export signing key
- **Endpoint:** `GET /v1/keys/{key_id}`

**Response**
- **Status:** `200 OK` when found, `404 Not Found` if the key ID is unknown.
- **Body:**
```json
{
  "key_id": "key-2024-01",
  "algorithm": "Ed25519",
  "encoding": "base64",
  "public_key": "base64-encoded-ed25519-public-key"
}
```

## Behavior
- Export jobs start in `queued` status.
- Create export requests reject bodies larger than the configured payload size limit.
- A worker claims the next available job and processes entries in pages.
- Each exported line is JSON with:
  - `seq`, `event_id`, `received_at`, `occurred_at`, `source_system`,
    `payload_hash`, `payload_canonical`, `prev_chain_hash`, `chain_hash`, `payload_ptr`
  - `payload_canonical` is the canonical JSON string used to compute `payload_hash`.
- Export line ordering is stable and deterministic:
  - Events are ordered by `seq` ascending within the requested range.
  - JSON fields are emitted in the order listed above.
  - Gzip headers are normalized so identical inputs produce identical bytes.
- Deterministic artifacts:
  - `events.jsonl.gz` bytes are deterministic for a given tenant, range, and ledger contents.
  - `manifest.json` bytes are deterministic for a given tenant, range, root hash, and signing key.
  - `manifest.json.generated_at` is set to `range_end` (UTC) to keep the manifest deterministic.
- A rolling root hash is computed with:
  `root = sha256(prev_root + "\n" + chain_hash)`, starting from an empty string.
  - If the export has no events, `root` is `sha256("")`.
- The root hash is signed using Ed25519 with the active export signing key.
- On success, the job is marked `done` with artifact pointer, root hash, signature,
  and `signing_key_id`.
- On failure, the job is marked `failed` and includes the error message.
- `GET /v1/keys/{key_id}` returns the public key for any configured export signing
  key ID.
- Public keys are returned as base64-encoded Ed25519 public keys.
- Operators must retain any historical signing keys in configuration to keep
  public-key retrieval available for past exports.

## Data / Storage
- The events file is written as gzip-compressed JSONL to:
  `exports/<tenant_id>/<export_id>/events.jsonl.gz`.
- A `manifest.json` file is written to:
  `exports/<tenant_id>/<export_id>/manifest.json` with:
  - tenant ID, range, `generated_at` (equal to `range_end` in UTC), event counts,
    first/last sequence, root hash, signature, algorithm identifiers, and key ID
    (`signing_key_id`).
- Exports include the canonical payload string so payload-hash verification can be performed
  fully offline from the export alone.

## Config
- `EXPORT_SIGNING_KEYS_B64` holds one or more Ed25519 private keys encoded as
  `key_id:base64` pairs, separated by commas.
- `EXPORT_SIGNING_ACTIVE_KID` selects which key ID signs new exports.
- When `EXPORT_SIGNING_KEYS_B64` is unset, `EXPORT_SIGNING_KEY_B64` is used as a
  single signing key and `EXPORT_SIGNING_KEY_ID` (default `v0.1`) is used as the key ID.

## Failure modes
- Unknown export IDs return `404 Not Found`.
- Create export requests return `413 Payload Too Large` when the request body exceeds the
  configured payload size limit.
- Export processing failures mark the job as `failed` and include the error message.

## Acceptance criteria
- Creating an export returns `202 Accepted` and a queued job ID.
- Export worker writes `events.jsonl.gz` and `manifest.json` for the job.
- Completed jobs report `status: done` with `artifact_ptr`, `root_chain_hash`, and `signature`.
- Completed jobs include `signing_key_id` indicating the key used to sign the export.
- Export lines include `payload_canonical` for offline payload-hash verification.

## How to test
- Automated:
  - `go test ./internal/jobs -run TestExportBytesDeterministic`.
  - `INTEGRATION_TESTS=1 go test ./internal/jobs -run TestExportJobWritesArtifacts`.
- Manual: create an export, wait for the worker, then download and inspect `events.jsonl.gz`.
