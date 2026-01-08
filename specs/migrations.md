# Database migrations

Chronicler manages database changes with versioned migrations in `migrations/`.

## Migration format

- Migrations are stored as numbered `*.up.sql`/`*.down.sql` pairs.
- The migration runner applies only new versions and records applied versions in the
  database (via the migration tool's bookkeeping table).
- Applied versions are tracked in the `schema_migrations` table, which is managed by
  the migration tool and is not included in `migrations/schema.sql`.

## Schema snapshot

- `migrations/schema.sql` contains a single-file snapshot of the current schema.
- Every migration change **must** update `migrations/schema.sql` to match the latest schema.

## Running migrations

- `make migrate` runs the migration command, which applies any pending migrations from
  `migrations/`.
