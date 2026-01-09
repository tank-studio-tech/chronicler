# GitHub webhook receiver (optional)

This optional emitter receives GitHub webhooks, verifies signatures, filters governance events, and forwards them to Chronicler. It is stateless and push-only.

## Setup

1. **Deploy** the service (Docker or Kubernetes).
2. **Configure GitHub webhook** for your repository or organization:
   - **Payload URL:** `https://<your-host>/github/webhook`
   - **Content type:** `application/json`
   - **Secret:** must match `GITHUB_WEBHOOK_SECRET`
   - **Events to enable:**
     - Branch protection rule
     - Repository
     - Member

## Configuration

Environment variables:

- `CHRONICLER_URL` (required): base URL for the Chronicler API.
- `CHRONICLER_TENANT_ID` (required): tenant ID sent as `X-Tenant-ID`.
- `GITHUB_WEBHOOK_SECRET` (required): HMAC secret used to verify `X-Hub-Signature-256`.
- `FORWARD_RULES` (optional): comma-separated `event:action` pairs, supports wildcard actions (`event:*`).
  - Defaults (when empty):
    - `branch_protection_rule:created`
    - `branch_protection_rule:edited`
    - `branch_protection_rule:deleted`
    - `member:added`
    - `member:removed`
    - `repository:edited`
- `LISTEN_ADDR` (optional): listen address (default `:8080`).
- `MAX_BODY_BYTES` (optional): max request size (default `1048576`).

### Example FORWARD_RULES

```
FORWARD_RULES=branch_protection_rule:*,member:added,member:removed,repository:edited
```

## Local run

```
export CHRONICLER_URL=http://localhost:8080
export CHRONICLER_TENANT_ID=tenant-id
export GITHUB_WEBHOOK_SECRET=supersecret
export FORWARD_RULES=branch_protection_rule:edited

go run ./integrations/github/webhook-receiver
```

## Manual curl test

```
payload='{"action":"edited","repository":{"full_name":"octo/repo"}}'
signature=$(printf '%s' "$payload" | openssl dgst -sha256 -hmac "$GITHUB_WEBHOOK_SECRET" | awk '{print "sha256=" $2}')

curl -i \
  -H "X-GitHub-Event: branch_protection_rule" \
  -H "X-GitHub-Delivery: test-delivery" \
  -H "X-Hub-Signature-256: $signature" \
  -H "Content-Type: application/json" \
  -d "$payload" \
  http://localhost:8080/github/webhook
```
