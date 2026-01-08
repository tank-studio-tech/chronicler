package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"chronicler/internal/model"
	"chronicler/internal/service"
)

type Handler struct {
	Ingest          *service.IngestService
	Verify          VerifyService
	Export          *service.ExportService
	Keys            SigningKeyService
	Idempotency     *service.IdempotencyService
	DB              ReadinessChecker
	ObjectStore     ObjectStoreChecker
	MaxBatchSize    int
	MaxPayloadBytes int
}

type VerifyService interface {
	Verify(ctx context.Context, tenantID, payloadHash string) (model.VerifyResponse, error)
}

type SigningKeyService interface {
	GetPublicKey(ctx context.Context, keyID string) (model.SigningKey, error)
}

type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

type ObjectStoreChecker interface {
	Check(ctx context.Context) error
}

func NewRouter(handler Handler, tenantMiddleware func(http.Handler) http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.RequestLogger(&requestLogFormatter{}))
	r.Use(middleware.Recoverer)

	r.Get("/healthz", handler.handleHealth)
	r.Get("/readyz", handler.handleReady)

	r.Route("/v1", func(r chi.Router) {
		if tenantMiddleware != nil {
			r.Use(tenantMiddleware)
		}
		r.Post("/events:batch", handler.handleIngest)
		r.Get("/verify", handler.handleVerify)
		r.Post("/exports", handler.handleCreateExport)
		r.Get("/exports/{export_id}", handler.handleGetExport)
		r.Get("/keys/{key_id}", handler.handleGetSigningKey)
	})

	return r
}

func (h Handler) handleIngest(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		logHandlerError(r, "tenant missing", nil)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	h.limitBody(w, r, h.maxIngestBodyBytes())
	if h.Idempotency == nil {
		logHandlerError(r, "idempotency service unavailable", nil)
		http.Error(w, "ingest unavailable", http.StatusServiceUnavailable)
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		logHandlerError(r, "idempotency key missing", nil)
		http.Error(w, "Idempotency-Key required", http.StatusBadRequest)
		return
	}
	var batch model.BatchRequest
	if err := decodeJSON(r.Body, &batch); err != nil {
		h.writeDecodeError(w, r, err)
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
			logHandlerError(r, "batch too large", err)
			http.Error(w, "batch too large", http.StatusBadRequest)
		case errors.Is(err, service.ErrPayloadTooLarge):
			logHandlerError(r, "payload too large", err)
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		default:
			logHandlerError(r, "ingest failed", err)
			http.Error(w, "ingest failed", http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"receipts": response})
}

func (h Handler) handleVerify(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		logHandlerError(r, "tenant missing", nil)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	payloadHash := r.URL.Query().Get("payload_hash")
	if payloadHash == "" {
		logHandlerError(r, "payload_hash missing", nil)
		http.Error(w, "payload_hash required", http.StatusBadRequest)
		return
	}
	response, err := h.Verify.Verify(r.Context(), tenantID, payloadHash)
	if err != nil {
		logHandlerError(r, "verify failed", err)
		http.Error(w, "verify failed", http.StatusInternalServerError)
		return
	}
	if response.Exists && !response.Valid {
		log.Printf("verify_invalid tenant_id=%s payload_hash=%s", tenantID, payloadHash)
		writeJSON(w, http.StatusConflict, response)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h Handler) handleCreateExport(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		logHandlerError(r, "tenant missing", nil)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	h.limitBody(w, r, h.maxExportBodyBytes())
	var request model.ExportRequest
	if err := decodeJSON(r.Body, &request); err != nil {
		h.writeDecodeError(w, r, err)
		return
	}
	job, err := h.Export.CreateJob(r.Context(), tenantID, request)
	if err != nil {
		logHandlerError(r, "export failed", err)
		http.Error(w, "export failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"export_id": job.ExportID, "status": job.Status})
}

func (h Handler) handleGetExport(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := TenantID(r.Context())
	if !ok {
		logHandlerError(r, "tenant missing", nil)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	exportID := chi.URLParam(r, "export_id")
	if exportID == "" {
		logHandlerError(r, "export_id missing", nil)
		http.Error(w, "export_id required", http.StatusBadRequest)
		return
	}
	job, err := h.Export.GetJob(r.Context(), tenantID, exportID)
	if err != nil {
		logHandlerError(r, "export not found", err)
		http.Error(w, "export not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h Handler) handleGetSigningKey(w http.ResponseWriter, r *http.Request) {
	if h.Keys == nil {
		logHandlerError(r, "signing key service unavailable", nil)
		http.Error(w, "signing key service unavailable", http.StatusServiceUnavailable)
		return
	}
	keyID := chi.URLParam(r, "key_id")
	if keyID == "" {
		logHandlerError(r, "key_id missing", nil)
		http.Error(w, "key_id required", http.StatusBadRequest)
		return
	}
	response, err := h.Keys.GetPublicKey(r.Context(), keyID)
	if err != nil {
		if errors.Is(err, service.ErrSigningKeyNotFound) {
			logHandlerError(r, "signing key not found", err)
			http.Error(w, "signing key not found", http.StatusNotFound)
			return
		}
		logHandlerError(r, "signing key lookup failed", err)
		http.Error(w, "signing key lookup failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h Handler) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	checks := make(map[string]string)
	ready := true

	if h.DB == nil {
		checks["database"] = "unconfigured"
		ready = false
	} else if err := h.DB.Ping(ctx); err != nil {
		checks["database"] = err.Error()
		ready = false
	}

	if h.ObjectStore == nil {
		checks["object_store"] = "unconfigured"
		ready = false
	} else if err := h.ObjectStore.Check(ctx); err != nil {
		checks["object_store"] = err.Error()
		ready = false
	}

	if !ready {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "not_ready",
			"checks": checks,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func logHandlerError(r *http.Request, message string, err error) {
	reqID := middleware.GetReqID(r.Context())
	if reqID == "" {
		reqID = "unknown"
	}
	if err != nil {
		log.Printf("request_id=%s %s: %v", reqID, message, err)
		return
	}
	log.Printf("request_id=%s %s", reqID, message)
}

type requestLogFormatter struct{}

func (f *requestLogFormatter) NewLogEntry(r *http.Request) middleware.LogEntry {
	return &requestLogEntry{req: r, start: time.Now()}
}

type requestLogEntry struct {
	req   *http.Request
	start time.Time
}

func (e *requestLogEntry) Write(status, bytes int, _ http.Header, elapsed time.Duration, _ interface{}) {
	reqID := middleware.GetReqID(e.req.Context())
	if reqID == "" {
		reqID = "unknown"
	}
	log.Printf(
		"request_id=%s method=%s path=%s status=%d bytes=%d duration=%s",
		reqID,
		e.req.Method,
		e.req.URL.Path,
		status,
		bytes,
		elapsed,
	)
}

func (e *requestLogEntry) Panic(v interface{}, _ []byte) {
	reqID := middleware.GetReqID(e.req.Context())
	if reqID == "" {
		reqID = "unknown"
	}
	log.Printf("request_id=%s panic=%v", reqID, v)
}

func decodeJSON(body io.ReadCloser, target any) error {
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func (h Handler) limitBody(w http.ResponseWriter, r *http.Request, maxBytes int64) {
	if maxBytes <= 0 {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
}

func (h Handler) maxIngestBodyBytes() int64 {
	if h.MaxBatchSize <= 0 || h.MaxPayloadBytes <= 0 {
		return 0
	}
	const batchEnvelopeBytes = 256
	perEvent := int64(h.MaxPayloadBytes + batchEnvelopeBytes)
	return int64(h.MaxBatchSize) * perEvent
}

func (h Handler) maxExportBodyBytes() int64 {
	if h.MaxPayloadBytes <= 0 {
		return 0
	}
	return int64(h.MaxPayloadBytes)
}

func (h Handler) writeDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		logHandlerError(r, "payload too large", err)
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	logHandlerError(r, "invalid json", err)
	http.Error(w, "invalid json", http.StatusBadRequest)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
