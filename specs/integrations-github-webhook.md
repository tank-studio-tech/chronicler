# Spec: GitHub webhook receiver integration

## Summary
The GitHub webhook receiver integration is an optional, stateless add-on that verifies incoming GitHub webhooks, filters for high-signal governance events, and forwards mapped events to Chronicler’s ingestion API.

## Goals
- Accept and authenticate GitHub webhook deliveries via HMAC SHA-256 signatures.
- Filter incoming events with an allowlist of event/action pairs.
- Map supported GitHub events to Chronicler’s event schema and forward them to `/v1/events:batch`.
- Use idempotency keys based on the GitHub delivery ID (or a stable fallback hash) for safe retries.

## Non-goals (optional)
- Polling GitHub APIs.
- Persistent storage, queues, or background processing.
- Full coverage of all GitHub webhook event types.
- Mutating or configuring Chronicler core behavior.

## API / Interfaces
- **POST** `/github/webhook`
  - Headers:
    - `X-Hub-Signature-256`: `sha256=<hex(hmac_sha256(secret, raw_body))>`
    - `X-GitHub-Event`: event name
    - `X-GitHub-Delivery`: delivery UUID
  - Body: raw GitHub webhook payload.
  - Responses:
    - `200 OK` when filtered or forwarded successfully.
    - `413 Request Entity Too Large` when payload exceeds the configured limit.
    - `401 Unauthorized` when the signature header is missing.
    - `403 Forbidden` when the signature is invalid.
    - `5xx` when forwarding to Chronicler fails.

- **Forwarding** to Chronicler:
  - **POST** `${CHRONICLER_URL}/v1/events:batch`
  - Headers:
    - `Content-Type: application/json`
    - `X-Tenant-ID: ${CHRONICLER_TENANT_ID}`
    - `Idempotency-Key: ${X-GitHub-Delivery}` (or fallback hash when missing)
  - Body:
    - `{ "events": [ ...mapped events... ] }`

## Behavior
- **Signature verification**
  - The receiver reads `GITHUB_WEBHOOK_SECRET` and verifies `X-Hub-Signature-256` against the raw body.
  - Missing signatures return `401`; invalid signatures return `403`.
- **Body size limits**
  - Requests over the configured size limit are rejected with `413`.
- **Filtering**
  - The receiver extracts `event` from `X-GitHub-Event` and `action` from `.action` in the JSON payload.
  - If `.action` is missing, it is treated as `__none__`.
  - Only events matching `FORWARD_RULES` are forwarded; others return `200` and are logged as filtered.
- **Event mapping**
  - Supported event types (initial):
    - `branch_protection_rule` with actions `created|edited|deleted`
    - `member` with actions `added|removed`
    - `repository` with action `edited`
  - If an event is allowed by the filter but has no mapping implementation, the receiver logs `unmapped` and returns `200` without forwarding.
- **Idempotency**
  - Uses `X-GitHub-Delivery` as `Idempotency-Key` when present.
  - When missing, a stable SHA-256 hash of `X-GitHub-Event` + raw body is used.
- **Observability**
  - Logs include delivery id, event, action, whether the webhook was forwarded, the reason (filtered/unmapped), and Chronicler response status.
  - Raw payloads and secrets are never logged.

## Data / Storage (optional)
- Stateless; no persistent storage is used.

## Config
- `CHRONICLER_URL` (required): Base URL for the Chronicler API.
- `CHRONICLER_TENANT_ID` (required): Tenant ID sent as `X-Tenant-ID` when forwarding.
- `GITHUB_WEBHOOK_SECRET` (required): HMAC secret for webhook signature verification.
- `FORWARD_RULES` (optional): Comma-separated `event:action` pairs. Supports wildcard actions (`event:*`).
  - Default (when empty):
    - `branch_protection_rule:created`
    - `branch_protection_rule:edited`
    - `branch_protection_rule:deleted`
    - `member:added`
    - `member:removed`
    - `repository:edited`
- `LISTEN_ADDR` (optional): HTTP listen address (default `:8080`).
- `MAX_BODY_BYTES` (optional): Maximum request size in bytes (default `1048576`).

## Failure modes
- `401 Unauthorized`: Missing `X-Hub-Signature-256` header.
- `403 Forbidden`: Signature mismatch.
- `400 Bad Request`: Missing `X-GitHub-Event` or invalid JSON.
- `413 Request Entity Too Large`: Payload exceeds size limit.
- `5xx`: Forwarding errors or non-2xx responses from Chronicler.

## Acceptance criteria
- Valid GitHub webhook payloads with correct signatures are accepted.
- Only allowlisted event/action pairs are forwarded.
- Mapped events are forwarded to Chronicler with the expected schema and idempotency key.
- Unsupported mappings are acknowledged with `200` and no forward.
- Invalid signatures are rejected with `401/403`.
- Oversized payloads are rejected with `413`.

## How to test
- `go test ./integrations/github/webhook-receiver`
- Manually send a signed webhook payload to `/github/webhook` and verify forwarding to Chronicler.
