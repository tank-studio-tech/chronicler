# Event taxonomy

## Purpose

This spec defines the canonical shape and naming rules for events recorded by Chronicler.

The goal is to ensure that:
- events from different systems are readable in a shared timeline
- emitters remain consistent
- search by actor and subject remains predictable
- source-specific meaning is preserved

This spec does not define transport or emitter behavior. It defines the event model only.

---

## Event type format

`event_type` must follow this format:

`<source>.<resource>.<action>`

Examples:
- `github.branch_protection_rule.updated`
- `github.repo_member.added`
- `kubernetes.secret.updated`
- `azure.role_assignment.created`
- `entra.group_member.added`

### Rules

- `source` identifies the originating system of record
- `resource` identifies the object or concept that changed
- `action` identifies what happened to that resource
- all segments must be lowercase
- segments must use `_` instead of spaces or hyphens

---

## Allowed action vocabulary

Emitters must map provider-specific actions into the following canonical action set whenever possible.

### Lifecycle actions
- `created`
- `updated`
- `deleted`

### Membership and access actions
- `added`
- `removed`
- `granted`
- `revoked`

### Workflow and approval actions
- `requested`
- `approved`
- `rejected`
- `completed`
- `failed`

### Enforcement actions
- `allowed`
- `denied`

### Mapping rule

If the source system uses a provider-specific action that does not match one of the canonical actions, the emitter must:
- choose the closest canonical action for `event_type`
- preserve the original provider action in `metadata.provider_action`

Example:

```json
{
  "event_type": "github.branch_protection_rule.updated",
  "metadata": {
    "provider_action": "edited"
  }
}
```

---

## Actor model

`actor` identifies the user, service, or application that caused the event.

Required shape:

```json
{
  "type": "source.actor_kind",
  "id": "stable-identifier"
}
```

Examples:
- `github.user`
- `github.app`
- `kubernetes.user`
- `azure.user`
- `azure.service_principal`
- `entra.user`
- `system`

### Rules
- `actor.type` must be source-qualified
- `actor.id` must be stable within the source system
- if the source actor is unknown, emitters may use:
  - `actor.type = "system"`
  - `actor.id = "unknown"`

---

## Subject model

`subject` identifies the object affected by the event.

Required shape:

```json
{
  "type": "source.resource_kind",
  "id": "stable-identifier"
}
```

Examples:
- `github.repo`
- `github.branch_protection_rule`
- `kubernetes.secret`
- `kubernetes.clusterrolebinding`
- `azure.role_assignment`
- `entra.group_member`

### Rules
- `subject.type` must be source-qualified
- `subject.id` must be stable and deterministic
- `subject.id` should include source-native identifiers when possible
- if a source does not provide a stable identifier, the emitter may derive one from source fields documented in the integration spec

---

## Metadata rules

`metadata` contains non-core details that are useful for interpretation or later export.

Metadata may include:
- source-native identifiers
- source-native action names
- repo or namespace names
- cluster or subscription identifiers
- relevant timestamps
- category or classification labels

Metadata must not include:
- secrets
- credentials
- private key material
- large raw provider payloads
- opaque nested blobs that are not needed for later interpretation

Emitters should prefer small, explicit metadata fields over dumping source payloads.

---

## Optional category field

Emitters may include a high-level category in metadata to support grouping across systems.

Suggested categories:
- `access_change`
- `policy_change`
- `deployment_change`
- `configuration_change`
- `secret_change`
- `identity_change`
- `approval_event`
- `runtime_event`

`metadata.category` is optional and does not replace `event_type`.

---

## Source fidelity

Chronicler preserves source-system meaning.

Emitters must not flatten all providers into generic event types such as:
- `resource.changed`
- `access.updated`
- `policy.modified`

Source context is required for audit interpretation and must remain visible in `event_type`, `actor.type`, and `subject.type`.

---

## Search expectations

The event taxonomy is designed to support exact-match lookup by:
- `event_type`
- `actor.type`
- `actor.id`
- `subject.type`
- `subject.id`

This spec does not define free-text search, analytics, or correlation.

---

## Out of scope

This spec does not define:
- emitter transport
- webhook verification
- cloud polling mechanisms
- UI or visualization
- compliance interpretation
