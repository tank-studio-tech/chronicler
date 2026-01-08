package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"chronicler/internal/model"
	"chronicler/internal/service"
)

type stubVerifyService struct {
	response model.VerifyResponse
	err      error
}

func (s stubVerifyService) Verify(_ context.Context, _, _ string) (model.VerifyResponse, error) {
	return s.response, s.err
}

type stubSigningKeyService struct {
	response model.SigningKey
	err      error
}

func (s stubSigningKeyService) GetPublicKey(_ context.Context, _ string) (model.SigningKey, error) {
	return s.response, s.err
}

func TestVerifyInvalidReturnsConflict(t *testing.T) {
	handler := Handler{
		Verify: stubVerifyService{
			response: model.VerifyResponse{
				Exists:     true,
				Valid:      false,
				EventID:    "evt_1",
				Seq:        1,
				ReceivedAt: time.Date(2024, 4, 2, 12, 0, 0, 0, time.UTC),
				ChainHash:  "sha256:bad",
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/verify?payload_hash=sha256:deadbeef", nil)
	req = req.WithContext(WithTenantID(req.Context(), "tenant_1"))
	recorder := httptest.NewRecorder()

	handler.handleVerify(recorder, req)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d", http.StatusConflict, recorder.Code)
	}
}

func TestGetSigningKeyNotFound(t *testing.T) {
	handler := Handler{
		Keys: stubSigningKeyService{err: service.ErrSigningKeyNotFound},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/keys/key-missing", nil)
	ctx := chi.NewRouteContext()
	ctx.URLParams.Add("key_id", "key-missing")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, ctx))
	req = req.WithContext(WithTenantID(req.Context(), "tenant_1"))
	recorder := httptest.NewRecorder()

	handler.handleGetSigningKey(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, recorder.Code)
	}
}

func TestGetSigningKeyReturnsKey(t *testing.T) {
	handler := Handler{
		Keys: stubSigningKeyService{
			response: model.SigningKey{
				KeyID:     "key-2024-01",
				Algorithm: "Ed25519",
				Encoding:  "base64",
				PublicKey: "abcd",
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/keys/key-2024-01", nil)
	ctx := chi.NewRouteContext()
	ctx.URLParams.Add("key_id", "key-2024-01")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, ctx))
	req = req.WithContext(WithTenantID(req.Context(), "tenant_1"))
	recorder := httptest.NewRecorder()

	handler.handleGetSigningKey(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
}
