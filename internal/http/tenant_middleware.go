package http

import (
	"net/http"
	"strings"

	"chronicler/internal/storage/postgres"
)

func TenantMiddleware(store *postgres.Store, defaultTenantID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID := defaultTenantID
			headerTenant := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
			if headerTenant != "" {
				tenantID = headerTenant
			}
			if err := store.EnsureTenant(r.Context(), tenantID); err != nil {
				http.Error(w, "tenant unavailable", http.StatusServiceUnavailable)
				return
			}
			ctx := WithTenantID(r.Context(), tenantID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
