# Spec: Health Endpoints

## Summary
The API exposes health endpoints for liveness and readiness checks so operators can probe process health and dependency connectivity.

## Goals
- Provide a lightweight liveness check that confirms the HTTP server is running.
- Provide a readiness check that verifies PostgreSQL and S3 connectivity.

## Non-goals (optional)
- Performing deep application diagnostics beyond dependency reachability.

## API / Interfaces
- `GET /healthz`
  - Response: `200 OK` with JSON body `{"status":"ok"}`.
- `GET /readyz`
  - Response: `200 OK` with JSON body `{"status":"ready"}` when dependencies are reachable.
  - Response: `503 Service Unavailable` with JSON body `{"status":"not_ready","checks":{...}}` when dependency checks fail.

## Behavior
- `/healthz` does not access external dependencies.
- `/readyz` checks:
  - PostgreSQL connectivity via a ping.
  - S3 bucket access via a head bucket request.
- `/readyz` responds with a per-check error string in `checks` when a dependency is unavailable or unconfigured.

## Data / Storage (optional)
- No persistent data is created by health endpoints.

## Config
- Health endpoints rely on the existing database and S3 configuration used by the API.

## Failure modes
- Database ping fails: `/readyz` returns `503` and `checks.database` contains the error string.
- S3 head bucket fails: `/readyz` returns `503` and `checks.object_store` contains the error string.
- Missing dependency wiring: `/readyz` returns `503` with `checks` indicating `unconfigured`.

## Acceptance criteria
- `GET /healthz` returns `200 OK` with `{"status":"ok"}`.
- `GET /readyz` returns `200 OK` with `{"status":"ready"}` when both dependencies succeed.
- `GET /readyz` returns `503 Service Unavailable` with `{"status":"not_ready"}` and `checks` entries when a dependency fails.

## How to test
- `curl -sS http://localhost:8080/healthz`
- `curl -sS http://localhost:8080/readyz`
