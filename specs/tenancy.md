# Tenancy Resolution

## Summary
Chronicler treats every request as belonging to a tenant. The tenant ID is resolved by middleware
and stored in the request context for downstream services.

## Behavior
- The default tenant ID is provided by the `DEFAULT_TENANT_ID` configuration value.
- If an `X-Tenant-ID` header is present and non-empty, it overrides the default tenant.
- The tenant is ensured in persistent storage on every request; if creation or lookup fails,
  the request is rejected.
- All HTTP handlers require a tenant ID in context and return `401 Unauthorized` if it is missing.

## Failure modes
- `503 Service Unavailable` if tenant creation/lookup fails.
- `401 Unauthorized` if the handler does not receive a tenant in the request context.

## Acceptance criteria
- Requests without `X-Tenant-ID` use `DEFAULT_TENANT_ID`.
- Requests with `X-Tenant-ID` use the provided tenant.
- Tenants are created lazily and stored before ingest/verify/export logic runs.

## How to test
- Manual: send requests with and without `X-Tenant-ID` and verify the tenant in stored data.
