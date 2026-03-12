# Emitter model

## Purpose

This spec defines the contract for systems that translate external events into Chronicler events.

Emitters reduce time-to-first-evidence by connecting high-signal event sources to Chronicler without changing Chronicler core.

Emitters are optional add-ons.

---

## Design intent

Emitters exist to:
- receive or observe events from a source system
- map them into the Chronicler event schema
- push them into Chronicler using `/v1/events:batch`

Emitters do not:
- change Chronicler core behavior
- store long-term source payloads
- interpret policy or compliance meaning
- perform analytics

---

## Core principles

### Push-only ingestion
Emitters must send events to Chronicler.
Chronicler core does not pull data from source systems.

### Stateless by default
Emitters should be stateless unless the source system requires local state for correctness.

### Small and auditable
Emitters should be easy to read, reason about, and deploy.
Complex orchestration belongs outside the emitter.

### Source truth preserved
Emitters must preserve the source system identity and important source-native identifiers.

---

## Deployment model

Emitters are deployed separately from Chronicler core.

They may be:
- separate services in the same cluster
- sidecar-like add-ons
- standalone forwarding workers

Emitters must not be compiled into or required by Chronicler core.

---

## Required behavior

Every emitter must:
1. identify the source event
2. map it into one or more Chronicler events
3. send those events to `/v1/events:batch`
4. use a stable idempotency strategy
5. avoid leaking sensitive data

---

## Idempotency

Emitters must use a stable idempotency key when forwarding to Chronicler.

Preferred sources:
- source-delivery ID
- source event ID
- deterministic hash of stable source fields if no native ID exists

The idempotency strategy must be documented in the integration-specific spec.

---

## Event mapping

All mapped events must conform to:
- `specs/event-taxonomy.md`
- Chronicler core event schema

Every integration spec must define:
- supported source event types
- canonical `event_type` mappings
- actor mapping
- subject mapping
- metadata fields emitted

---

## Sensitive data handling

Emitters must not send:
- secret values
- credentials
- token contents
- private key material
- raw payloads unless explicitly justified and documented

Emitters may send:
- identifiers
- timestamps
- source-native action names
- small, relevant metadata fields

---

## Failure behavior

Emitters must fail loudly enough for operators to notice.

Recommended behavior:
- invalid input or invalid signatures: reject
- temporary delivery failure to Chronicler: return retryable failure when source supports retries
- unsupported but accepted source events: log minimal context and drop or ignore, as defined per integration

Emitters must not silently mutate source meaning.

---

## Observability

Emitters should log:
- source event type
- source delivery identifier
- forward decision
- Chronicler response status

Emitters must not log:
- full source payloads
- secrets
- private headers

---

## Configuration

Emitters may expose configuration for:
- source credentials or shared secrets
- target Chronicler URL
- tenant selection
- event filtering rules

Configuration must be documented in the integration-specific spec.

---

## Out of scope

This spec does not define:
- one specific source system
- Kubernetes manifests
- auth between emitter and Chronicler
- hosted deployment patterns
