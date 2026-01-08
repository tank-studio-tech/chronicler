# Releases

Chronicler releases are tag-driven and correspond exactly to the tagged commit.

## Release artifacts

Each release publishes:

* Docker image: `ghcr.io/tank-studio-tech/chronicler:vX.Y.Z`
* Database schema snapshot: `db/schema.sql` (stored in the tagged commit)
* Migration SQL file at `migrations/vX.Y.Z.sql` (always included, may be a no-op, stored in the tagged commit)

## Invariants

* Tags are immutable and act as the source of truth for release contents.
* Release assets are built from the tagged commit and must match the repository
  state at that tag.
* A release is invalid if the migration file for the tag is missing.
