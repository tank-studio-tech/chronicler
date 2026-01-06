package http

import "context"

type contextKey string

const tenantKey contextKey = "tenant_id"

func WithTenantID(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, tenantKey, tenantID)
}

func TenantID(ctx context.Context) (string, bool) {
	value := ctx.Value(tenantKey)
	if value == nil {
		return "", false
	}
	tenantID, ok := value.(string)
	return tenantID, ok
}
