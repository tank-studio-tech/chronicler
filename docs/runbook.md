# Runbook

This document describes how to operate Chronicler in production environments.

---

## Deployment Model

Chronicler is stateless and expects:

* External PostgreSQL
* External S3-compatible object storage
* External security controls (auth, rate limiting)

All persistent state lives outside the application.

---

## Server Lifecycle

The API process handles `SIGINT` and `SIGTERM` for graceful shutdown.

* In-flight HTTP requests are drained with a 10-second shutdown timeout.
* The PostgreSQL connection pool closes after the HTTP server shuts down.
* HTTP server timeouts are fixed: read header 5s, read 30s, write 30s, idle 60s.

---

## Database Migrations

Chronicler uses versioned schema migrations tracked in a `schema_versions` table.

### Schema Initialization (Fresh Install)

Apply the canonical schema snapshot from `db/schema.sql`:

```bash
psql "$DATABASE_URL" -f db/schema.sql
```

This creates all tables (including `schema_versions`) and records the current
version.

### Applying Migrations (Upgrade)

Apply migrations before deploying new versions. Migrations must be applied in
order, one file per release tag:

```bash
chronicler migrate --file migrations/vX.Y.Z.sql
```

* Migrations are forward-only and append-only (never edit old files).
* Applying the same migration twice fails cleanly.
* There is no supported downgrade path.
* **Do not** auto-run migrations on app startup; upgrades are operator-controlled.

### Checking the Current Version

```sql
SELECT version, applied_at
FROM schema_versions
ORDER BY applied_at DESC
LIMIT 1;
```

---

## Database Roles & Permissions

Chronicler expects separate roles for migrations and application access:

* Migration role: full DDL permissions to create tables, functions, and triggers.
* Application role:
  * `SELECT`/`INSERT` on `ledger_events`
  * `SELECT`/`UPDATE` on `tenant_cursors`
  * No `UPDATE`/`DELETE` on `ledger_events` (database triggers reject mutations even if granted)

Keep `ledger_events` append-only by restricting privileges and relying on the immutability trigger.

---

## Key Management

### Master Key (`MASTER_KEY_B64`)

Used for encrypting sensitive internal data.

* Must be 32 bytes, base64-encoded
* **Must never change** after initial deployment
* Loss of this key results in permanent data loss

---

### Export Signing Keys

Used to sign exports.

#### Single Key (Simple Setup)

```bash
EXPORT_SIGNING_KEY_B64
EXPORT_SIGNING_KEY_ID=v0.1
```

#### Rotating Keys (Recommended)

```bash
EXPORT_SIGNING_KEYS_B64=key1:<base64>,key2:<base64>
EXPORT_SIGNING_ACTIVE_KID=key2
```

Rotation procedure:

1. Add new key to `EXPORT_SIGNING_KEYS_B64`
2. Set `EXPORT_SIGNING_ACTIVE_KID`
3. Deploy
4. Old exports remain verifiable

#### Public Key Distribution

Chronicler exposes public signing keys over the API so auditors can verify exports.

* Retrieve a key by ID: `GET /v1/keys/{key_id}`
* Response contains the Ed25519 public key as base64
* Ensure every historical signing key remains configured so the endpoint can
  serve keys for older exports

If the API is behind an access-controlled perimeter, provide auditors with
network access or cache the key responses for them out-of-band.

---

## Backup & Recovery

Required backups:

* PostgreSQL database
* S3 export artifacts (optional but recommended)

Chronicler itself contains no mutable state.

---

## Health Checks

Chronicler provides Kubernetes-friendly probes on the API service:

* Liveness: `GET /healthz` returns `200` when the HTTP server is running.
* Readiness: `GET /readyz` returns `200` only when PostgreSQL and S3 are reachable.

Recommended probe settings:

* Liveness: path `/healthz`, period 10s, timeout 2s, failure threshold 3.
* Readiness: path `/readyz`, period 10s, timeout 2s, failure threshold 3.

---

## Observability

* Logs are always enabled
* Tracing is optional (OpenTelemetry)
* No event payloads are logged

Metrics and alerting should focus on:

* Request failures
* Export job failures
* Storage availability

---

## Failure Modes

| Failure                    | Impact              |
| -------------------------- | ------------------- |
| Database unavailable       | Ingest fails        |
| Object storage unavailable | Exports fail        |
| Signing key lost           | Future exports fail |
| Master key lost            | Data unrecoverable  |

---

## Security Expectations

Operators are expected to provide:

* Authentication
* Authorization
* Rate limiting
* Network isolation

Chronicler assumes a trusted perimeter.

---

## Upgrades

Recommended upgrade flow:

1. Apply migrations
2. Deploy new application version
3. Verify health checks
4. Resume traffic

No rolling upgrade constraints exist.

---

## Releases

Chronicler releases are tag-based and cut from immutable git tags.

* Image tags match the git tag (for example, `v0.2.0`).
* Every release must include `db/schema.sql` and a matching migration file at
  `migrations/vX.Y.Z.sql`, which are attached as release assets.
