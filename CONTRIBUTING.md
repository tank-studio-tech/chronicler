# Contributing to Chronicler

Thanks for contributing to Chronicler! This project follows **Spec-Driven Development (SDD)**.
The specs in `/specs` define the expected behavior of the system **as it exists today**.

## Spec-Driven Development workflow

1. **Start with the spec**
   - New features require a new spec file in `/specs`.
   - Bug fixes must update the existing spec to clarify the correct behavior.
2. **Implement the change**
   - Keep changes focused and aligned with the spec.
3. **Validate behavior**
   - Add or update tests as needed.
   - Run the relevant checks (see below).

If code and spec disagree, update the spec first to capture the intended current behavior.

## Repository layout

- `cmd/` — application entry points
- `internal/` — core services, storage, and HTTP handling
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

## Pull request checklist

- [ ] Spec added or updated in `/specs`
- [ ] Tests updated/added for behavior changes
- [ ] `make test` passes
- [ ] `make lint` passes
