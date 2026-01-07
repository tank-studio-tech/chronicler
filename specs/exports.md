# Export Jobs

## Summary
Chronicler supports asynchronous exports of ledger entries over a time range. Clients create an
export job via the API and poll for completion.

## API: create export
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

### Response
- **Status:** `202 Accepted`
- **Body:**
```json
{ "export_id": "exp_...", "status": "queued" }
```

## API: get export status
- **Endpoint:** `GET /v1/exports/{export_id}`
- **Headers:**
  - `X-Tenant-ID` (optional; defaults to `DEFAULT_TENANT_ID`)

### Response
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
  "error": null
}
```

## Export worker behavior
- Export jobs start in `queued` status.
- A worker claims the next available job and processes entries in pages.
- Each exported line is JSON with:
  - `seq`, `event_id`, `received_at`, `occurred_at`, `source_system`,
    `payload_hash`, `prev_chain_hash`, `chain_hash`, `payload_ptr`
- The events file is written as gzip-compressed JSONL to:
  `exports/<tenant_id>/<export_id>/events.jsonl.gz`.
- A rolling root hash is computed with:
  `root = sha256(prev_root + "\n" + chain_hash)`, starting from an empty string.
  - If the export has no events, `root` is `sha256("")`.
- The root hash is signed using Ed25519 with the export signing key.
- A `manifest.json` file is written to:
  `exports/<tenant_id>/<export_id>/manifest.json` with:
  - tenant ID, range, event counts, first/last sequence, root hash, signature,
    algorithm identifiers, and key ID.
- On success, the job is marked `done` with artifact pointer, root hash, signature.
- On failure, the job is marked `failed` and includes the error message.

## Acceptance criteria
- Creating an export returns `202 Accepted` and a queued job ID.
- Export worker writes `events.jsonl.gz` and `manifest.json` for the job.
- Completed jobs report `status: done` with `artifact_ptr`, `root_chain_hash`, and `signature`.

## How to test
- Automated: run `INTEGRATION_TESTS=1 go test ./internal/jobs -run TestExportJobWritesArtifacts`.
- Manual: create an export, wait for the worker, then download and inspect `events.jsonl.gz`.
