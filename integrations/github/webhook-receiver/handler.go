package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

type Server struct {
	config Config
	client *http.Client
}

func NewServer(config Config) *Server {
	return &Server{
		config: config,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/github/webhook", s.handleWebhook)
	return mux
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.config.MaxBodyBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	signature := r.Header.Get("X-Hub-Signature-256")
	if signature == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if !verifySignature(s.config.WebhookSecret, rawBody, signature) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	eventName := r.Header.Get("X-GitHub-Event")
	if eventName == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	var payload webhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	action := payload.Action
	if action == "" {
		action = actionNone
	}

	receivedAt := time.Now().UTC()
	deliveryID := r.Header.Get("X-GitHub-Delivery")

	if !s.config.Rules.Matches(eventName, action) {
		log.Printf("github_webhook delivery_id=%s event=%s action=%s forwarded=false reason=filtered", deliveryID, eventName, action)
		w.WriteHeader(http.StatusOK)
		return
	}

	events, ok := MapEvent(eventName, payload, deliveryID, receivedAt)
	if !ok {
		log.Printf("github_webhook delivery_id=%s event=%s action=%s forwarded=false reason=unmapped", deliveryID, eventName, action)
		w.WriteHeader(http.StatusOK)
		return
	}

	idempotencyKey := deliveryID
	if idempotencyKey == "" {
		idempotencyKey = computeFallbackIdempotency(eventName, rawBody)
	}

	status, err := s.forwardEvents(r.Context(), idempotencyKey, events)
	if err != nil {
		log.Printf("github_webhook delivery_id=%s event=%s action=%s forwarded=true status=%d err=%v", deliveryID, eventName, action, status, err)
		w.WriteHeader(http.StatusBadGateway)
		return
	}

	log.Printf("github_webhook delivery_id=%s event=%s action=%s forwarded=true status=%d", deliveryID, eventName, action, status)
	w.WriteHeader(http.StatusOK)
}

func (s *Server) forwardEvents(ctx context.Context, idempotencyKey string, events []ChroniclerEvent) (int, error) {
	payload := ChroniclerBatch{Events: events}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("marshal payload: %w", err)
	}

	url := fmt.Sprintf("%s/v1/events:batch", s.config.ChroniclerURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", s.config.TenantID)
	req.Header.Set("Idempotency-Key", idempotencyKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("forward to chronicler: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("chronicler responded %d", resp.StatusCode)
	}

	return resp.StatusCode, nil
}

func verifySignature(secret string, body []byte, signatureHeader string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

func computeFallbackIdempotency(eventName string, body []byte) string {
	mac := sha256.Sum256(append([]byte(eventName+":"), body...))
	return hex.EncodeToString(mac[:])
}
