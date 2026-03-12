# Chronicler Roadmap

This document describes the intended evolution of Chronicler.

It exists to clarify:
- what is included today
- what is intentionally out of scope
- what “v1.0” means for this project

This is not a commitment to dates or delivery.
Scope may change if it improves correctness, safety, or clarity.

---

## Guiding Principles

- Chronicler prioritizes audit integrity over convenience
- Features that weaken immutability or verifiability will not be added
- Infrastructure concerns (auth, rate limiting, networking) remain external
- Chronicler will remain a recording system, not an analysis platform

---

## v0.1 – Initial Public Release (Current)

Status: Available

### Included
- Append-only event ingestion per tenant
- Immutable event receipts with hash chaining
- Deterministic, signed exports
- Offline export verification
- Explicit trust boundaries (no auth, no rate limiting)
- Operator-controlled database migrations
- Auditor-facing documentation
- Kustomize-based Kubernetes deployment
- OpenTelemetry tracing (optional)

### Explicitly Out of Scope
- Authentication and authorization
- Rate limiting
- UI or dashboards
- Analytics or correlation
- Free-text search
- Secrets storage or management
- Hosted service offering

---

## v0.2 – Operability & Evidence Retrieval

Focus: Making evidence easier to locate without turning Chronicler into a SIEM.

### Planned
- Exact-match event lookup by:
  - actor (type + id)
  - subject (type + id)
- Improved export metadata clarity
- Stronger DB-level guardrails for append-only enforcement
- Additional verification tooling (CLI helpers)
- Reference evidence emitters (starting with GitHub webhook receiver)
  - Optional, deployed separately from core
  - First emitter: GitHub webhook events (branch protection, membership, repository settings)
  - See `specs/emitter-model.md` and `specs/evidence-sources.md`

### Still Out of Scope
- Aggregations
- Free-form filtering
- Visual investigation tools
- Alerting

---

## v0.x – Hardening Phase

Between v0.2 and v1.0, changes are expected to focus on:
- robustness
- clarity
- operational safety

Examples:
- clearer failure modes
- better error messages
- stronger invariants
- improved documentation

No major new product direction is expected in this phase.

---

## v1.0 – Stable Audit Primitive

Definition of v1.0

v1.0 does not mean feature-complete.
It means trust-complete.

### v1.0 criteria
- Stable data model
- Stable export format
- Stable verification process
- Backward compatibility guarantees
- Clear long-term support expectations
- High confidence in audit defensibility

### Explicit Non-Goals for v1.0
- Becoming a compliance framework
- Becoming a SIEM
- Becoming a policy engine
- Providing hosted infrastructure

---

## After v1.0 (Intentionally Vague)

Future work may include:
- Additional export formats
- Improved tooling around verification
- Optional reference integrations (e.g. Kubernetes controllers)

Any expansion beyond Chronicler’s core responsibility will be evaluated conservatively.

---

## What Will Never Be on This Roadmap

To avoid ambiguity, the following are explicitly excluded:
- User-facing dashboards
- Analytics pipelines
- AI-driven insights
- Alerting systems
- “Compliance as a Service” features

Chronicler’s role is to record facts, not interpret them.

---

## Final Note

If you are looking for:
- dashboards
- analytics
- alerting
- compliance automation

Chronicler is probably not the right tool.

If you need:
- verifiable evidence
- immutability
- audit-grade exports

That is exactly what this project exists to provide.
