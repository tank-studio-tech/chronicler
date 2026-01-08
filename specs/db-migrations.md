# Spec: Database Migrations & Version Tracking

## Summary
Chronicler tracks database schema versions using release-tagged migration files
and a `schema_versions` table. Operators apply schema snapshots for fresh
installs and apply versioned migrations sequentially between releases.

## Goals
- Provide an authoritative schema snapshot (`db/schema.sql`) for new installs.
- Provide one migration file per release tag in `migrations/vX.Y.Z.sql` (may be a no-op).
- Record applied schema versions in `schema_versions` for auditability.
- Prevent applying the same migration version more than once.

## Non-goals (optional)
- Automatic migrations on application startup.
- Downward migrations or rollbacks.

## API / Interfaces
- CLI:
  - `chronicler migrate --file migrations/vX.Y.Z.sql`
  - Reads `DATABASE_URL`.
  - Fails if the file is missing or the version is already applied.
- Local tooling:
  - `make migrate` runs `chronicler migrate --file /app/${MIGRATION_FILE}` inside the Docker Compose `api` service.

## Behavior
- Fresh installs:
  - Apply `db/schema.sql` to create the schema.
  - `schema_versions` is created and seeded with the current version.
- Upgrades:
  - Apply migration files in order from oldest to newest.
  - Each migration file is applied in a transaction where possible.
  - The migration inserts its version into `schema_versions`.
- Migration files are append-only and never edited after release.

## Data / Storage (optional)
- Table: `schema_versions`
  - `version TEXT PRIMARY KEY`
  - `applied_at TIMESTAMPTZ NOT NULL DEFAULT now()`

## Config
- `DATABASE_URL` is required for migration operations.

## Failure modes
- Missing migration file returns an error and no database changes.
- Re-applying a migration version returns an error and no database changes.
- SQL errors during migration roll back the transaction.

## Acceptance criteria
- `db/schema.sql` creates `schema_versions`.
- Applying a migration file records its version in `schema_versions`.
- Applying the same migration twice fails cleanly.
- Operators can query the latest version from `schema_versions`.

## How to test
- `go test ./internal/migrations`
