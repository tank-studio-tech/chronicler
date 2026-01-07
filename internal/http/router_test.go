package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chronicler/internal/model"
)

type stubVerifyService struct {
	response model.VerifyResponse
	err      error
}

func (s stubVerifyService) Verify(_ context.Context, _, _ string) (model.VerifyResponse, error) {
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
