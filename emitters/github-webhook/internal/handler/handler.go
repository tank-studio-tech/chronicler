package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github-webhook-emitter/internal/config"
	"github-webhook-emitter/internal/filter"
	"github-webhook-emitter/internal/mapper"
)

// Handler processes incoming GitHub webhook requests.
type Handler struct {
	cfg     *config.Config
	rules   filter.Ruleset
	client  *http.Client
}

// New creates a Handler from the given config.
func New(cfg *config.Config) *Handler {
	return &Handler{
		cfg:   cfg,
		rules: filter.Parse(cfg.ForwardRules),
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// ServeHTTP handles POST /github/webhook.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	deliveryID := r.Header.Get("X-GitHub-Delivery")
	githubEvent := r.Header.Get("X-GitHub-Event")
	receiveTime := time.Now().UTC()

	// Read and size-limit the raw body. The raw body is required for signature
	// verification before JSON decoding.
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, h.cfg.MaxBodyBytes+1))
	if err != nil {
		slog.Error("failed to read body", "delivery_id", deliveryID, "error", err)
		http.Error(w, "failed to read body", http.StatusInternalServerError)
		return
	}
	if int64(len(rawBody)) > h.cfg.MaxBodyBytes {
		slog.Warn("body too large", "delivery_id", deliveryID, "event", githubEvent)
		http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		return
	}

	// Verify HMAC SHA-256 signature before touching the payload.
	sig := r.Header.Get("X-Hub-Signature-256")
	if sig == "" {
		slog.Warn("missing signature", "delivery_id", deliveryID, "event", githubEvent)
		http.Error(w, "missing X-Hub-Signature-256", http.StatusBadRequest)
		return
	}
	if !verifySignature(h.cfg.GithubWebhookSecret, sig, rawBody) {
		slog.Warn("invalid signature", "delivery_id", deliveryID, "event", githubEvent)
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	// Decode JSON payload.
	var payload map[string]any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		slog.Warn("invalid json", "delivery_id", deliveryID, "event", githubEvent, "error", err)
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	action, _ := payload["action"].(string)
	if action == "" {
		action = "__none__"
	}

	// Apply forward rules. Return 200 on ignored events to avoid GitHub retries.
	if !h.rules.Match(githubEvent, action) {
		slog.Info("event ignored by rules", "delivery_id", deliveryID, "event", githubEvent, "action", action, "forwarded", false)
		w.WriteHeader(http.StatusOK)
		return
	}

	// Map to Chronicler event schema.
	result, err := mapper.Map(githubEvent, deliveryID, receiveTime, payload)
	if err != nil {
		slog.Info("event has no mapper", "delivery_id", deliveryID, "event", githubEvent, "action", action, "forwarded", false, "reason", err.Error())
		// Return 200 to GitHub — the event matched rules but we have no mapper yet.
		w.WriteHeader(http.StatusOK)
		return
	}

	// Build the idempotency key. Prefer X-GitHub-Delivery.
	idempotencyKey := deliveryID
	if idempotencyKey == "" {
		idempotencyKey = deterministicKey(githubEvent, action, rawBody)
	}

	// Forward to Chronicler.
	chroniclerStatus, err := h.forward(result.Events, idempotencyKey)
	if err != nil {
		slog.Error("failed to forward to chronicler", "delivery_id", deliveryID, "event", githubEvent, "action", action, "error", err)
		http.Error(w, "failed to forward event", http.StatusBadGateway)
		return
	}

	slog.Info("event forwarded", "delivery_id", deliveryID, "event", githubEvent, "action", action, "forwarded", true, "chronicler_status", chroniclerStatus)
	w.WriteHeader(http.StatusOK)
}

// forward sends the mapped events to Chronicler's batch ingest endpoint.
func (h *Handler) forward(events []mapper.Event, idempotencyKey string) (int, error) {
	body, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		return 0, fmt.Errorf("marshal events: %w", err)
	}

	url := strings.TrimRight(h.cfg.ChroniclerURL, "/") + "/v1/events:batch"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	if h.cfg.ChroniclerTenantID != "" {
		req.Header.Set("X-Tenant-ID", h.cfg.ChroniclerTenantID)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("send to chronicler: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 500 {
		return resp.StatusCode, fmt.Errorf("chronicler returned %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// verifySignature checks that the X-Hub-Signature-256 header value matches the
// HMAC SHA-256 of body computed with secret.
func verifySignature(secret, sigHeader string, body []byte) bool {
	const prefix = "sha256="
	if !strings.HasPrefix(sigHeader, prefix) {
		return false
	}
	sigHex := sigHeader[len(prefix):]
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)
	return hmac.Equal(sigBytes, expected)
}

// deterministicKey builds a fallback idempotency key when X-GitHub-Delivery is
// absent, using the event type, action, and a SHA-256 of the raw body.
func deterministicKey(githubEvent, action string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(githubEvent))
	h.Write([]byte(":"))
	h.Write([]byte(action))
	h.Write([]byte(":"))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}
