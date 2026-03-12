package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github-webhook-emitter/internal/config"
)

const testSecret = "test-secret"

// sign returns the X-Hub-Signature-256 header value for body signed with secret.
func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// newHandler builds a Handler pointed at a test Chronicler server.
func newHandler(chroniclerURL, rules string) *Handler {
	cfg := &config.Config{
		GithubWebhookSecret: testSecret,
		ChroniclerURL:       chroniclerURL,
		ChroniclerTenantID:  "tenant-test",
		ForwardRules:        rules,
		MaxBodyBytes:        1 * 1024 * 1024,
		Port:                "8080",
	}
	return New(cfg)
}

func webhookBody(t *testing.T, event, action string) []byte {
	t.Helper()
	payload := map[string]any{
		"action": action,
		"rule":   map[string]any{"id": "1", "name": "main"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return b
}

func TestMissingSignatureRejects(t *testing.T) {
	h := newHandler("http://unused", "branch_protection_rule:created")
	body := webhookBody(t, "branch_protection_rule", "created")

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "branch_protection_rule")
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	// No X-Hub-Signature-256

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestInvalidSignatureRejects(t *testing.T) {
	h := newHandler("http://unused", "branch_protection_rule:created")
	body := webhookBody(t, "branch_protection_rule", "created")

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "branch_protection_rule")
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	req.Header.Set("X-Hub-Signature-256", "sha256="+strings.Repeat("00", 32))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestWrongMethodRejects(t *testing.T) {
	h := newHandler("http://unused", "branch_protection_rule:created")

	req := httptest.NewRequest(http.MethodGet, "/github/webhook", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rec.Code)
	}
}

func TestBodyTooLargeRejects(t *testing.T) {
	cfg := &config.Config{
		GithubWebhookSecret: testSecret,
		ChroniclerURL:       "http://unused",
		ForwardRules:        "branch_protection_rule:created",
		MaxBodyBytes:        10, // tiny limit
		Port:                "8080",
	}
	h := New(cfg)

	body := webhookBody(t, "branch_protection_rule", "created") // will exceed 10 bytes
	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "branch_protection_rule")
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413, got %d", rec.Code)
	}
}

func TestUnmatchedEventReturns200(t *testing.T) {
	// Rules only allow member:added, but we send push event.
	h := newHandler("http://unused", "member:added")
	body := webhookBody(t, "push", "created")

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "push")
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	// Must return 200 to prevent GitHub retry storms.
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for ignored event, got %d", rec.Code)
	}
}

func TestSuccessfulForwardReturns200(t *testing.T) {
	var received []byte
	chronicler := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"receipts":[]}`))
	}))
	defer chronicler.Close()

	h := newHandler(chronicler.URL, "branch_protection_rule:created")
	body := webhookBody(t, "branch_protection_rule", "created")

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "branch_protection_rule")
	req.Header.Set("X-GitHub-Delivery", "delivery-42")
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if len(received) == 0 {
		t.Error("expected chronicler to receive a request body")
	}

	// Verify the forwarded payload has the expected event type.
	var batch map[string]any
	if err := json.Unmarshal(received, &batch); err != nil {
		t.Fatalf("unmarshal forwarded body: %v", err)
	}
	events, _ := batch["events"].([]any)
	if len(events) == 0 {
		t.Fatal("expected at least one event in forwarded batch")
	}
	evt, _ := events[0].(map[string]any)
	if evt["event_type"] != "github.branch_protection_rule.created" {
		t.Errorf("forwarded event_type = %v, want github.branch_protection_rule.created", evt["event_type"])
	}
}

func TestChroniclerIdempotencyKeyIsDeliveryID(t *testing.T) {
	var gotIdempotencyKey string
	chronicler := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIdempotencyKey = r.Header.Get("Idempotency-Key")
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer chronicler.Close()

	h := newHandler(chronicler.URL, "member:added")
	payload := map[string]any{
		"action": "added",
		"member": map[string]any{"login": "charlie"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "member")
	req.Header.Set("X-GitHub-Delivery", "unique-delivery-id")
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if gotIdempotencyKey != "unique-delivery-id" {
		t.Errorf("Idempotency-Key = %q, want unique-delivery-id", gotIdempotencyKey)
	}
}

func TestChronicler5xxReturnsBadGateway(t *testing.T) {
	chronicler := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer chronicler.Close()

	h := newHandler(chronicler.URL, "branch_protection_rule:created")
	body := webhookBody(t, "branch_protection_rule", "created")

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "branch_protection_rule")
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected 502 on chronicler 5xx, got %d", rec.Code)
	}
}

func TestTenantIDHeaderForwarded(t *testing.T) {
	var gotTenantID string
	chronicler := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTenantID = r.Header.Get("X-Tenant-ID")
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer chronicler.Close()

	h := newHandler(chronicler.URL, "member:added")
	payload := map[string]any{
		"action": "added",
		"member": map[string]any{"login": "someone"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/github/webhook", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "member")
	req.Header.Set("X-GitHub-Delivery", "d1")
	req.Header.Set("X-Hub-Signature-256", sign(testSecret, body))

	h.ServeHTTP(httptest.NewRecorder(), req)

	if gotTenantID != "tenant-test" {
		t.Errorf("X-Tenant-ID = %q, want tenant-test", gotTenantID)
	}
}

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"action":"created"}`)
	cases := []struct {
		name      string
		sigHeader string
		want      bool
	}{
		{"valid", sign(testSecret, body), true},
		{"wrong secret", sign("wrong", body), false},
		{"missing prefix", hex.EncodeToString([]byte("abc")), false},
		{"empty", "", false},
		{"bad hex", "sha256=zzzz", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := verifySignature(testSecret, tc.sigHeader, body)
			if got != tc.want {
				t.Errorf("verifySignature(%q) = %v, want %v", tc.sigHeader, got, tc.want)
			}
		})
	}
}
