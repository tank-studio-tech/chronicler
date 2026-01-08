# Chronicler credibility and scope (v0.1)

## What Chronicler guarantees
- **Append-only ledger per tenant.** Ingested events are assigned a monotonically increasing
  sequence number (`seq`) and chained by `chain_hash`.
- **Receipts for every ingested event.** Each receipt includes `payload_hash` and `chain_hash`
  so clients can later verify inclusion and integrity.
- **Verification by payload hash.** `/v1/verify` confirms whether a payload hash exists and
  whether its stored chain hash validates against the ledger.
- **Signed exports.** Export jobs produce a gzip-compressed JSONL file plus a `manifest.json`
  containing the root chain hash and an Ed25519 signature. The manifest includes `signing_key_id`.

## What Chronicler does NOT provide
- **Not a SIEM or log analytics engine.** There is no search UI, query engine, or alerting.
- **Not a policy engine.** Chronicler does not enforce compliance rules or approvals.
- **Not compliance automation.** There is no retention automation, certification workflow,
  or audit reporting beyond exports and receipts.
- **Not multi-tenant isolation beyond header-based tenancy.** Auth is header-based and must be
  protected by the caller’s network and identity controls.

## Verification flow (payload_hash, chain_hash, receipts)
1. Ingest returns a receipt with `payload_hash` and `chain_hash`.
2. The chain hash is computed as:
   `sha256(payload_hash + "\n" + prev_chain_hash + "\n" + received_at)`.
3. `/v1/verify?payload_hash=...`:
   - Returns `exists: false` if the payload hash is not found.
   - Returns `exists: true, valid: true` when the chain hash validates.
   - Returns `409 Conflict` with `valid: false` when a hash mismatch is detected.

## Export validation (signature, root hash, key ID)
1. Export files are deterministic and ordered by `seq`.
2. A rolling root hash is computed as `root = sha256(prev_root + "\n" + chain_hash)`.
3. The root hash is signed with the active Ed25519 key.
4. `manifest.json` includes:
   - `root_chain_hash`, `signature`, `signing_key_id`, and algorithm identifiers.
5. Fetch the Ed25519 public key for `signing_key_id` via `GET /v1/keys/{key_id}`.
6. To validate an export, verify the signature against that public key and recompute the
   root hash from the exported events. Export lines include `payload_canonical` so the
   payload hash can be recomputed fully offline.

## Failure modes and detection
- **Verification failure:** returns `409 Conflict` and logs `tenant_id` + `payload_hash`.
- **Export failure:** job status is `failed` with an error message; workers log the failure.
- **Storage or database errors:** return `500` and are surfaced in request logs.

Chronicler intentionally avoids logging payload content or attaching payloads to traces/metrics.
