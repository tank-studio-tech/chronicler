# Chronicler – Project Context & Design Intent

This document provides **high-level context** for humans and coding agents working on Chronicler.

It explains *why this project exists*, *what it is trying to be*, and *what it must never become*.

If you are about to add a feature and feel unsure whether it belongs here, read this first.

---

## What Chronicler Is

Chronicler is an **audit-grade event recording system**.

It exists to record **claims about things that happened** in a system and make those claims:

* immutable
* ordered
* verifiable later
* exportable in a deterministic, signed form

Chronicler is intentionally boring software.
Boring is a feature.

---

## The Core Problem We Are Solving

Most systems that “log” important events fail auditors for predictable reasons:

* logs rotate
* logs are mutable
* logs are filtered
* logs are optimized for debugging, not evidence

Chronicler exists to answer one question reliably:

> “Can you prove that this event happened, when it happened, and that it was not altered later?”

Everything in this repository should serve that question.

---

## What Chronicler Is Explicitly *Not*

Chronicler must **not** become any of the following:

* a SIEM
* a log aggregation platform
* an analytics engine
* a policy engine
* a compliance automation tool
* a UI-heavy investigation product
* a secrets manager
* a general-purpose event bus

If a feature pulls the project in one of these directions, it is probably out of scope.

---

## Design Philosophy

### Append-Only by Default

Once data is accepted, it must not be mutated or deleted.
There are no “admin overrides” for historical data.

### Separation of Concerns

Chronicler does not enforce:

* authentication
* authorization
* rate limiting

These are **infrastructure responsibilities**, not application logic.
This is intentional and enables safe self-hosting.

### Facts, Not Interpretation

Chronicler records *that* something happened.
It does not judge whether it was correct, allowed, or compliant.

Interpretation happens elsewhere.

---

## Event Model Intent

An event represents a **claim**, not a truth guarantee.

Example:

> “The Kubernetes API observed Secret X change at time T.”

Chronicler does not verify:

* whether the change was good
* whether it should have happened
* whether the data was correct

Only that the claim was recorded immutably.

---

## Immutability & Verification

Immutability is enforced through:

* append-only storage
* sequential ordering per tenant
* cryptographic hash chaining

Verification must be possible:

* offline
* without trusting the running system
* using only exported data and public keys

Any feature that weakens these guarantees is unacceptable.

---

## Deterministic Exports Are Sacred

Exports are part of the trust boundary.

They must remain:

* deterministic
* reproducible
* signed
* stable over time

Never introduce:

* non-deterministic ordering
* time-dependent formatting
* environment-specific behavior

---

## Search & Retrieval Philosophy

Search exists to **locate evidence**, not analyze it.

Allowed:

* exact-match lookups by actor and subject
* bounded time ranges
* deterministic ordering

Not allowed:

* free-text search
* arbitrary JSON filtering
* analytics or aggregation
* correlation logic

If users want analysis, they should export data and do it elsewhere.

---

## Kubernetes & Infrastructure Events

Chronicler is well-suited for recording **observed infrastructure events**, such as:

* Kubernetes resource changes
* secret rotations (without values)
* deployment rollouts
* controller actions

Chronicler should never ingest raw event firehoses.
Only intentional, filtered, high-signal events belong here.

---

## Scope Discipline

When in doubt, prefer:

* smaller features
* explicit documentation
* pushing complexity to surrounding systems

Chronicler should remain:

> “The place we send facts we may need to prove later.”

---

## Relationship to Specs

Chronicler follows **Spec-Driven Development**.

* `/specs` define *current behavior*
* specs are not aspirational
* code must reflect specs
* specs must reflect reality

If behavior changes, the spec must change first or immediately after.

---

## Final Rule

If a feature makes Chronicler:

* harder to explain to an auditor
* harder to reason about offline
* harder to trust in five years

It does not belong here.
