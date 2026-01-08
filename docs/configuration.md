# Configuration Reference

This reference describes Chronicler's runtime configuration, required secrets,
and external dependencies. It reflects the current behavior defined by
`.env.example` and `internal/config/config.go`.

## Environment variables

| Variable | Required | Default | Secret | Notes |
| --- | --- | --- | --- | --- |
| `ENV` | Optional | `dev` | No | Freeform environment label used in logs/telemetry. |
| `HTTP_ADDR` | Optional | `:8080` | No | HTTP bind address. |
| `DATABASE_URL` | **Required** | None | **Yes** | PostgreSQL connection string (includes credentials). Use `postgres://&lt;user&gt;:&lt;password&gt;@&lt;host&gt;:&lt;port&gt;/&lt;db&gt;?sslmode=require` or a stronger TLS mode; avoid committing credentials. |
| `S3_ENDPOINT` | **Required** | None | No | S3-compatible endpoint (scheme + host). |
| `S3_REGION` | Optional | `us-east-1` | No | AWS region for S3 SDK requests. |
| `S3_BUCKET` | **Required** | None | No | Bucket name for export artifacts. Must exist before startup. |
| `S3_ACCESS_KEY_ID` | Optional | None | **Yes** | Access key for the S3 endpoint (treat as a secret). |
| `S3_SECRET_ACCESS_KEY` | Optional | None | **Yes** | Secret key for the S3 endpoint. |
| `MASTER_KEY_B64` | **Required** | None | **Yes** | Base64-encoded 32-byte master key used for internal encryption. **Immutable after first deploy.** |
| `EXPORT_SIGNING_KEY_B64` | **Required** (unless using rotating keys) | None | **Yes** | Base64-encoded Ed25519 private key (64 bytes) for export signing. |
| `DEFAULT_TENANT_ID` | Optional | `default` | No | Fallback tenant when `X-Tenant-ID` is absent. |
| `MAX_BATCH_SIZE` | Optional | `500` | No | Max events per ingest batch. |
| `MAX_PAYLOAD_BYTES` | Optional | `16384` | No | Max bytes per event payload. |
| `EXPORT_WORKER_SLEEP` | Optional | `2s` | No | Delay between export job polling cycles. |
| `IDEMPOTENCY_TTL` | Optional | `24h` | No | Retention for idempotency records. |
| `EXPORT_PAGE_SIZE` | Optional | `1000` | No | Page size for export pagination. |
| `OTEL_ENABLED` | Optional | `false` | No | Enable OpenTelemetry tracing. |
| `OTEL_SERVICE_NAME` | Optional | `chronicler` | No | Service name for tracing. |
| `OTEL_SERVICE_VERSION` | Optional | empty string | No | Service version for tracing (example uses `dev`). |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Optional | None | No | OTLP HTTP endpoint for traces. |

### Signing key rotation variables

These are not in `.env.example` but are supported for rotating signing keys:

| Variable | Required | Default | Secret | Notes |
| --- | --- | --- | --- | --- |
| `EXPORT_SIGNING_KEYS_B64` | Optional | None | **Yes** | Comma-separated `key_id:base64` pairs for multiple signing keys. |
| `EXPORT_SIGNING_ACTIVE_KID` | Required when `EXPORT_SIGNING_KEYS_B64` is set | None | No | Key ID to use for new exports. |
| `EXPORT_SIGNING_KEY_ID` | Optional | `v0.1` | No | Key ID when using a single signing key. |

## External dependencies

### PostgreSQL

* **Roles & permissions**
  * Migration role: full DDL permissions (create tables, functions, triggers).
  * Application role:
    * `SELECT`/`INSERT` on `ledger_events`.
    * `SELECT`/`UPDATE` on `tenant_cursors`.
    * No `UPDATE`/`DELETE` on `ledger_events` (immutability is enforced by triggers).
* **Operational note:** ensure the connection string in `DATABASE_URL` uses the
  correct role per process (migrations vs. runtime).

### S3-compatible object storage

* **Bucket creation:** `S3_BUCKET` must exist before Chronicler starts.
* **Required IAM permissions:**
  * `s3:PutObject` for writing export artifacts.
  * `s3:GetObject` for reading export artifacts.
  * (Optional) `s3:ListBucket` if you expect tooling that enumerates objects.
* **Encryption:** enable bucket-level encryption (SSE-S3 or SSE-KMS) to protect
  export artifacts at rest.
* **Lifecycle/retention:** configure lifecycle rules that match your retention
  requirements for exports (Chronicler does not delete objects automatically).

## Secret management

Do not commit real secrets to the repository. Use an external secret manager
such as [ExternalSecrets](https://external-secrets.io) or
[SealedSecrets](https://github.com/bitnami-labs/sealed-secrets) to inject
`MASTER_KEY_B64`, `EXPORT_SIGNING_KEY_B64`, `DATABASE_URL`, and S3 credentials
at deploy time. The Kubernetes manifest in `deploy/k8s/secret.yaml` is an empty
template. If you need a local manifest for development, create
`deploy/k8s/secret.local.yaml` and keep it out of version control (see
`.gitignore`).

## Key management cautions

* **`MASTER_KEY_B64` immutability:** the master key is used to encrypt internal
  data. Rotating it is not supported; changing it renders existing data
  unrecoverable. Store and back it up securely before first deployment.
* **Export signing key rotation:** to rotate signing keys, use
  `EXPORT_SIGNING_KEYS_B64` + `EXPORT_SIGNING_ACTIVE_KID`. Keep historical keys
  configured so auditors can verify older exports via the public key endpoint.
