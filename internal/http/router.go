package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"notaris-api/internal/model"
	"notaris-api/internal/service"
)

type Handler struct {
	Ingest      *service.IngestService
	Verify      *service.VerifyService
	Export      *service.ExportService
	Idempotency *service.IdempotencyService
	Limiter     *rateLimiter
}

func NewRouter(handler Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)

	r.Route("/v1", func(r chi.Router) {
		r.Post("/events:batch", handler.handleIngest)
		r.Get("/verify", handler.handleVerify)
		r.Post("/exports", handler.handleCreateExport)
		r.Get("/exports/{export_id}", handler.handleGetExport)
	})

	return r
}

func (h Handler) handleIngest(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if h.Idempotency == nil {
		http.Error(w, "ingest unavailable", http.StatusServiceUnavailable)
		return
	}
	if h.Limiter != nil && !h.Limiter.allow(tenantID) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		http.Error(w, "Idempotency-Key required", http.StatusBadRequest)
		return
	}
	var batch model.BatchRequest
	if err := decodeJSON(r.Body, &batch); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	sourceSystem := r.Header.Get("X-Source-System")
	var sourcePtr *string
	if strings.TrimSpace(sourceSystem) != "" {
		sourcePtr = &sourceSystem
	}

	response, err := h.Idempotency.IngestWithIdempotency(r.Context(), tenantID, idempotencyKey, sourcePtr, batch)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrBatchTooLarge):
			http.Error(w, "batch too large", http.StatusBadRequest)
		case errors.Is(err, service.ErrPayloadTooLarge):
			http.Error(w, "payload too large", http.StatusBadRequest)
		default:
			http.Error(w, "ingest failed", http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"receipts": response})
}

func (h Handler) handleVerify(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	payloadHash := r.URL.Query().Get("payload_hash")
	if payloadHash == "" {
		http.Error(w, "payload_hash required", http.StatusBadRequest)
		return
	}
	response, err := h.Verify.Verify(r.Context(), tenantID, payloadHash)
	if err != nil {
		http.Error(w, "verify failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h Handler) handleCreateExport(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var request model.ExportRequest
	if err := decodeJSON(r.Body, &request); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	job, err := h.Export.CreateJob(r.Context(), tenantID, request)
	if err != nil {
		http.Error(w, "export failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"export_id": job.ExportID, "status": job.Status})
}

func (h Handler) handleGetExport(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	exportID := chi.URLParam(r, "export_id")
	if exportID == "" {
		http.Error(w, "export_id required", http.StatusBadRequest)
		return
	}
	job, err := h.Export.GetJob(r.Context(), tenantID, exportID)
	if err != nil {
		http.Error(w, "export not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func decodeJSON(body io.ReadCloser, target any) error {
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
