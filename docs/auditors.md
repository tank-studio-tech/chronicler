# Chronicler – Auditor Overview

This document is intended for external auditors reviewing systems that use **Chronicler** as part of their audit evidence pipeline.

Chronicler is not a compliance framework or policy engine. It is a **technical control** designed to provide strong guarantees around **event integrity, ordering, and export verification**.

---

## Scope of Responsibility

Chronicler is responsible for:

* Immutable recording of events after acceptance
* Cryptographic linkage of events per tenant
* Deterministic, signed export of recorded events

Chronicler is **not** responsible for:

* Determining which events should be recorded
* Enforcing access control or authorization
* Preventing clients from submitting false data
* Interpreting events for compliance decisions

---

## Integrity Guarantees

### Append-Only Ledger

Once an event is accepted:

* It cannot be modified
* It cannot be deleted
* It cannot be reordered within the same tenant

There is no API or administrative operation that allows mutation of historical events.

Storage-layer protections reinforce this:

* PostgreSQL triggers reject `UPDATE`/`DELETE` statements against `ledger_events`.
* Operational roles are expected to deny mutation privileges on `ledger_events`.
* Tenant cursor updates remain allowed for sequencing state.

---

### Event Receipts

Each accepted event produces a receipt containing:

* A sequential identifier
* A payload hash
* A chain hash

These receipts allow later verification that:

* The event was accepted by the system
* The event’s contents have not changed
* The event’s position in the sequence is intact

---

### Cryptographic Chaining

Events are linked per tenant using a hash chain.

For each event:

```
chain_hash = SHA256(
  payload_hash
  + "\n"
  + previous_chain_hash
  + "\n"
  + received_at_timestamp
)
```

Any modification, deletion, or insertion breaks the chain.

---

## Verification Model

Verification is **offline-friendly**.

An auditor can:

1. Obtain an export
2. Verify the export signature
3. Recompute payload and chain hashes
4. Confirm continuity without system access

No trust in the runtime system is required after export.

---

## Export Guarantees

Exports are:

* Deterministic for a given tenant and time range
* Signed using Ed25519
* Immutable once generated

Deterministic artifacts are defined as:

* `events.jsonl.gz` bytes are deterministic for a tenant and time range.
* `manifest.json` bytes are deterministic for a tenant and time range **when the signing key is the same**.
  * `manifest.json.generated_at` is set to the range end (UTC).
  * The manifest signature uses deterministic Ed25519, so identical inputs and key produce identical bytes.

---

## Key Management

* Export signing keys are controlled by the operator.
* Key rotation is supported without invalidating historical exports.
* Public keys required for verification are retained.

Loss of signing keys **does not affect historical integrity**, only future export generation.

### Obtaining the correct public key

Each export manifest includes a `signing_key_id`. Auditors retrieve the matching
public key by calling:

```
GET /v1/keys/{signing_key_id}
```

The response includes:

* `algorithm`: must be `Ed25519`
* `encoding`: `base64`
* `public_key`: the base64-encoded Ed25519 public key

Auditors should base64-decode `public_key` and use it to verify the export
signature. The key ID must match the `signing_key_id` in the export manifest.

---

## Multi-Tenancy

* Each tenant has an independent event chain.
* Events from different tenants are cryptographically isolated.
* Verification and exports are tenant-scoped.

---

## Security Boundaries

Chronicler intentionally does **not** implement:

* Authentication
* Authorization
* Rate limiting

These controls are expected to be enforced by infrastructure (API gateway, ingress, service mesh).

This separation allows:

* Easier auditing of trust boundaries
* Clear ownership of security responsibilities
* Safe self-hosting in regulated environments

---

## Known Limitations

* Chronicler cannot attest to the *truthfulness* of submitted events.
* If an upstream system fails to send an event, Chronicler cannot detect the omission.
* Chronicler does not prevent duplicate or semantically invalid events.

These risks must be addressed by process and surrounding controls.

---

## Intended Use in Audits

Chronicler is typically used to support:

* Change management evidence
* Deployment approval trails
* Access lifecycle tracking
* Incident response timelines

It should be evaluated as a **supporting control**, not a complete compliance solution.
