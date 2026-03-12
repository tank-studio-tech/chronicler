# GitHub webhook emitter

## Purpose

This spec defines the GitHub webhook receiver add-on for Chronicler.

The GitHub webhook emitter accepts GitHub webhook events, verifies authenticity, filters high-signal governance events, and forwards mapped events into Chronicler.

This emitter is optional and deployed separately from Chronicler core.

---

## Endpoint

The emitter exposes:

`POST /github/webhook`

It accepts GitHub webhook requests and processes them according to the rules in this spec.

---

## Signature verification

The emitter must verify `X-Hub-Signature-256` using HMAC SHA-256 over the raw request body.

Configuration:
- `GITHUB_WEBHOOK_SECRET`

Behavior:
- missing signature: reject with `400 Bad Request`
- invalid signature: reject with `401 Unauthorized`
- valid signature: continue

The raw request body must be used for verification before JSON decoding.

Body size must be limited to a configured maximum.

---

## Forwarding target

The emitter forwards accepted events to:

`POST ${CHRONICLER_URL}/v1/events:batch`

Headers:
- `Content-Type: application/json`
- `X-Tenant-ID: ${CHRONICLER_TENANT_ID}`
- `Idempotency-Key: <source-delivery-id>`

Configuration:
- `CHRONICLER_URL`
- `CHRONICLER_TENANT_ID`

---

## Idempotency

Preferred idempotency key:
- `X-GitHub-Delivery`

If `X-GitHub-Delivery` is missing, the emitter may derive a stable fallback key from:
- GitHub event type
- payload action
- deterministic payload hash

---

## Filtering model

Filtering uses allowlist rules with actions.

Configuration:
- `FORWARD_RULES`

Format:
- comma-separated `event:action` pairs
- `event:*` is allowed

Examples:
- `branch_protection_rule:created`
- `branch_protection_rule:updated`
- `branch_protection_rule:*`
- `member:added`

GitHub event type comes from:
- `X-GitHub-Event`

GitHub action comes from:
- payload field `action`
- if absent, use `__none__`

An event is forwarded only if a configured rule matches.

---

## Default forwarding rules

If `FORWARD_RULES` is unset, the emitter must use this default allowlist:

- `branch_protection_rule:created`
- `branch_protection_rule:edited`
- `branch_protection_rule:deleted`
- `member:added`
- `member:removed`
- `repository:edited`

The mapped Chronicler event types may normalize `edited` to `updated` while preserving the original action in metadata.

---

## Supported GitHub source events

### Branch protection rule
Source event:
- `branch_protection_rule`

Supported actions:
- `created`
- `edited`
- `deleted`

Mapped event types:
- `github.branch_protection_rule.created`
- `github.branch_protection_rule.updated`
- `github.branch_protection_rule.deleted`

Metadata:
- `provider_action`
- `repo`
- `owner`
- `rule_id` if present
- `branch_pattern` if present
- `github_delivery_id`

Subject:
- `subject.type = "github.branch_protection_rule"`
- `subject.id = "<owner>/<repo>:<rule_id-or-pattern>"`

---

### Repository member
Source event:
- `member`

Supported actions:
- `added`
- `removed`

Mapped event types:
- `github.repo_member.added`
- `github.repo_member.removed`

Metadata:
- `provider_action`
- `repo`
- `owner`
- `member_login`
- `github_delivery_id`

Subject:
- `subject.type = "github.repo_member"`
- `subject.id = "<owner>/<repo>:<member_login>"`

---

### Repository settings
Source event:
- `repository`

Supported actions:
- `edited`

Mapped event type:
- `github.repository.updated`

Metadata:
- `provider_action`
- `repo`
- `owner`
- `repository_id`
- `github_delivery_id`

Subject:
- `subject.type = "github.repository"`
- `subject.id = "<owner>/<repo>"`

---

## Actor mapping

Preferred actor source:
- `sender.login`

Mapping:
- if sender exists and represents a user:
  - `actor.type = "github.user"`
  - `actor.id = sender.login`
- if sender is a GitHub app:
  - `actor.type = "github.app"`
  - `actor.id = app.slug`
- otherwise:
  - `actor.type = "system"`
  - `actor.id = "unknown"`

---

## Occurred-at mapping

Preferred timestamp sources:
- event-specific GitHub payload timestamps where meaningful
- fallback: emitter receive time in UTC

The chosen timestamp must be documented in emitter code comments or README.

---

## Metadata restrictions

The emitter must not forward:
- full webhook payloads
- secrets
- credentials
- large nested objects

It may forward:
- small source identifiers
- action names
- repo names
- branch pattern or rule ID
- GitHub delivery ID

---

## Unsupported or unmatched events

If a webhook event:
- does not match `FORWARD_RULES`: ignore and log minimally
- matches a rule but has no implemented mapper: ignore and log minimally

In both cases, the emitter should return `200 OK` to GitHub to avoid retry storms unless forwarding failed after mapping.

---

## Logging

The emitter should log:
- GitHub delivery ID
- GitHub event type
- action
- forwarded: true or false
- reason when not forwarded
- Chronicler response status on forward

The emitter must not log raw webhook payloads.

---

## Out of scope

This spec does not define:
- GitHub audit log API ingestion
- GitHub Enterprise streaming
- polling-based collectors
- storage of raw GitHub events
- branch protection diff semantics
