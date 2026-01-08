# Contributing to Chronicler

Thanks for contributing to Chronicler! This project follows **Spec-Driven Development (SDD)**.
The specs in `/specs` define the expected behavior of the system **as it exists today**.

## Spec-Driven Development workflow

1. **Start with the spec**
   - New features require a new spec file in `/specs`.
   - Bug fixes must update the existing spec to clarify the correct behavior.
   - Specs must include Acceptance criteria and How to test sections.
2. **Implement the change**
   - Keep changes focused and aligned with the spec.
3. **Validate behavior**
   - Add or update tests as needed.
   - Run the relevant checks (see below).

If code and spec disagree, update the spec first to capture the intended current behavior.

## Principles

- Immutability first.
- Verifiable integrity.
- Operational simplicity.
- Observability by default.

## Observability guidelines

Goals:
- Provide observability for reliability, latency, and failure diagnosis.
- Do NOT let OTel affect business logic or correctness.
- Chronicler must behave identically if OTel is removed.

Rules:
1. Treat OTel as infrastructure-only.
   - No business logic may depend on tracing context, span state, or OTel configuration.
   - No branching or behavior changes based on whether tracing is enabled.
2. Instrument only system boundaries (high-level edges), not core logic.
   - Allowed points: HTTP request lifecycle, batch ingest handler start/end, DB transaction boundaries,
     object storage reads/writes, export job start/end.
   - Do NOT instrument: hashing/chain computation, crypto primitives, canonicalization, schema validation internals.
3. Use standard OpenTelemetry semantic conventions.
   - http.server.*, db.*, messaging.*, storage-related attributes (generic, not custom).
4. Data safety is critical.
   - Never attach payloads, event contents, metadata, or raw hashes to spans.
   - Safe attributes: tenant_id (internal or hashed), event_count, payload_size_bytes, success/failure flags,
     operation type (ingest/export/verify).
5. Metrics should be minimal and boring.
   - events_ingested_total, ingest_latency (p50/p95), export_duration,
     export_failures_total, verification_failures_total.
6. Tracing intent:
   - Traces answer “where did time or failure occur?”
   - Do NOT encode business meaning or audit semantics.
7. Logging:
   - Keep structured logs separate from OTel.
   - OTel is not a logging replacement.

Implementation guidance:
- Keep instrumentation thin and centralized (middleware/adapters).
- Avoid deep propagation of tracing concerns into domain code.
- Prefer fewer spans with clear boundaries over many fine-grained spans.

## Repository layout

- `cmd/` — application entry points
- `internal/` — core services, storage, and HTTP handling
- `db/schema.sql` — canonical database schema (used for initial database creation)
- `migrations/` — database migrations
- `deploy/` — deployment assets
- `specs/` — feature specifications (source of truth)

## Development commands

```bash
make up
make migrate
make test
make lint
```

Note: Docker Compose uses `db/schema.sql` to bootstrap a local database; production environments should apply migrations from `migrations/`.

## Database & Migrations

Chronicler ships a schema snapshot at `db/schema.sql` and one migration file per
release tag in `migrations/vX.Y.Z.sql` (may be a no-op). Use the schema snapshot
for fresh installs and apply migrations sequentially between releases. See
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

## Pull request checklist

- [ ] Spec added or updated in `/specs`
- [ ] Tests updated/added for behavior changes
- [ ] `make test` passes
- [ ] `make lint` passes
