# Spec: Tenancy Resolution

## Summary
Chronicler treats every request as belonging to a tenant. The tenant ID is resolved by middleware
and stored in the request context for downstream services.

## Goals
- Resolve a tenant ID for every request.
- Ensure tenants exist in persistent storage before handling requests.

## API / Interfaces
- **Header:** `X-Tenant-ID` (optional; defaults to `DEFAULT_TENANT_ID`).

## Behavior
- The default tenant ID is provided by the `DEFAULT_TENANT_ID` configuration value.
- If an `X-Tenant-ID` header is present and non-empty, it overrides the default tenant.
- The tenant is ensured in persistent storage on every request; if creation or lookup fails,
  the request is rejected.
- Tenant key creation is idempotent; if multiple requests attempt to create the same tenant key,
  the returned DEK always matches the persisted `tenant_keys` record.
- All HTTP handlers require a tenant ID in context and return `401 Unauthorized` if it is missing.

## Config
- `DEFAULT_TENANT_ID` defines the fallback tenant when no header is provided.

## Failure modes
- `503 Service Unavailable` if tenant creation/lookup fails.
- `401 Unauthorized` if the handler does not receive a tenant in the request context.

## Acceptance criteria
- Requests without `X-Tenant-ID` use `DEFAULT_TENANT_ID`.
- Requests with `X-Tenant-ID` use the provided tenant.
- Tenants are created lazily and stored before ingest/verify/export logic runs.

## How to test
- Manual: send requests with and without `X-Tenant-ID` and verify the tenant in stored data.
