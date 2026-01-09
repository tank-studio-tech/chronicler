package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func TestVerifySignature(t *testing.T) {
	secret := "supersecret"
	body := []byte("payload")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !verifySignature(secret, body, signature) {
		t.Fatalf("expected signature to be valid")
	}
	if verifySignature(secret, body, "sha256=deadbeef") {
		t.Fatalf("expected signature to be invalid")
	}
}

func TestRuleSetMatches(t *testing.T) {
	rules, err := ParseRuleSet("member:added,repository:*")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !rules.Matches("member", "added") {
		t.Fatalf("expected member:added to match")
	}
	if rules.Matches("member", "removed") {
		t.Fatalf("expected member:removed to be denied")
	}
	if !rules.Matches("repository", "edited") {
		t.Fatalf("expected repository:* to match")
	}
	if rules.Matches("branch_protection_rule", "edited") {
		t.Fatalf("expected branch_protection_rule:edited to be denied")
	}
}

func TestMapEventBranchProtectionRule(t *testing.T) {
	receivedAt := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	payload := webhookPayload{
		Action: "edited",
		Sender: sender{Login: "octocat", Type: "User"},
		Repository: repo{
			ID:       99,
			FullName: "octo/repo",
			Owner:    owner{Login: "octo"},
		},
		BranchProtectionRule: branchProtectionRule{
			ID:        42,
			Name:      "main",
			UpdatedAt: "2025-01-02T03:04:05Z",
		},
	}

	events, ok := MapEvent("branch_protection_rule", payload, "delivery-123", receivedAt)
	if !ok {
		t.Fatalf("expected mapping to succeed")
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}

	event := events[0]
	if event.EventType != "github.branch_protection_rule.edited" {
		t.Fatalf("unexpected event type: %s", event.EventType)
	}
	if event.Subject.ID != "octo/repo:42" {
		t.Fatalf("unexpected subject id: %s", event.Subject.ID)
	}
	if event.Metadata["repo"] != "octo/repo" {
		t.Fatalf("expected repo metadata")
	}
}
