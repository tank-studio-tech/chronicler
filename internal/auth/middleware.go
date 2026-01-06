package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	internalhttp "chronicler/internal/http"
	"chronicler/internal/storage/postgres"
)

var ErrUnauthorized = errors.New("unauthorized")

func Middleware(store *postgres.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID, err := authenticate(r.Context(), store, r.Header.Get("Authorization"))
			if err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			ctx := internalhttp.WithTenantID(r.Context(), tenantID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func authenticate(ctx context.Context, store *postgres.Store, header string) (string, error) {
	if header == "" {
		return "", ErrUnauthorized
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", ErrUnauthorized
	}
	apiKey := parts[1]
	keyID := apiKey
	if idx := strings.Index(apiKey, "."); idx > 0 {
		keyID = apiKey[:idx]
	}
	record, err := store.GetAPIKey(ctx, keyID)
	if err != nil {
		return "", ErrUnauthorized
	}
	if record.RevokedAt != nil {
		return "", ErrUnauthorized
	}
	if bcrypt.CompareHashAndPassword([]byte(record.KeyHash), []byte(apiKey)) != nil {
		return "", ErrUnauthorized
	}
	return record.TenantID, nil
}
