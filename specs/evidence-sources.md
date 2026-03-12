# Evidence sources

## Purpose

This spec describes the role of external evidence sources in Chronicler and the intended direction for emitter coverage.

Chronicler's value is not a single-source audit trail.
Its value is a single, immutable ledger that can consolidate evidence across systems.

---

## Product intent

Compliance and security teams often need to present evidence that spans multiple systems, including:
- source control and CI/CD
- runtime infrastructure
- cloud control plane
- identity systems
- secrets and configuration changes

Chronicler is intended to provide a single place to record and export those facts.

---

## Cross-system evidence model

Different systems remain different systems.
Chronicler does not erase that distinction.

Instead, it provides:
- one event schema
- one append-only ledger
- one verification model
- one export path

This allows auditors and operators to review a shared timeline without switching between multiple tools.

---

## Initial source families

### Code and delivery governance
Examples:
- GitHub
- GitLab

Typical events:
- branch protection changes
- approvals
- merges
- workflow completions

### Runtime infrastructure
Examples:
- Kubernetes audit logs

Typical events:
- role binding changes
- secret updates
- pod exec access
- config changes

### Cloud control plane
Examples:
- Azure activity logs
- AWS CloudTrail
- GCP audit logs

Typical events:
- role assignment changes
- policy changes
- resource updates
- key management events

### Identity governance
Examples:
- Entra ID
- Okta
- Google Workspace

Typical events:
- group membership changes
- admin role assignment
- MFA disablement
- service principal changes

---

## Reference emitters

Chronicler may provide reference emitters for common evidence sources.

Reference emitters are:
- optional
- deployed separately
- source-specific
- not part of Chronicler core

Reference emitters exist to reduce time-to-first-evidence, not to provide exhaustive provider coverage.

---

## Non-goals

Chronicler is not intended to:
- replace source-native audit logs
- mirror all provider events
- act as a SIEM
- provide source-specific dashboards
- guarantee comprehensive event coverage across every provider

Operators remain responsible for selecting which source systems matter and configuring the corresponding emitters.

---

## Design constraint

Emitters must focus on high-signal, audit-relevant events.

Chronicler should not ingest raw event firehoses by default.
Noise makes evidence harder to review and weakens the value of the ledger.

---

## Expected search use

The cross-system model is intended to support exact-match evidence lookup such as:
- all events for a specific actor
- all events involving a specific subject
- all events in a bounded time range

This spec does not define analytics, free-text search, or correlation features.

---

## Out of scope

This spec does not define:
- one specific emitter implementation
- provider-specific filtering syntax
- alerting or analytics
- UI or dashboards
