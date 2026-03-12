package mapper

import (
	"testing"
	"time"
)

var fixedTime = time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

// field is a helper to safely retrieve a typed value from an Event.
func field[T any](e Event, key string) (T, bool) {
	v, ok := e[key]
	if !ok {
		var zero T
		return zero, false
	}
	t, ok := v.(T)
	return t, ok
}

func nestedString(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func TestMapBranchProtectionRuleCreated(t *testing.T) {
	payload := map[string]any{
		"action": "created",
		"rule": map[string]any{
			"id":   "42",
			"name": "main",
		},
		"repository": map[string]any{
			"name":  "myrepo",
			"owner": map[string]any{"login": "myorg"},
		},
		"sender": map[string]any{
			"login": "alice",
			"type":  "User",
		},
	}

	result, err := Map("branch_protection_rule", "delivery-1", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(result.Events))
	}

	e := result.Events[0]

	eventType, _ := field[string](e, "event_type")
	if eventType != "github.branch_protection_rule.created" {
		t.Errorf("event_type = %q, want %q", eventType, "github.branch_protection_rule.created")
	}

	actor, _ := field[map[string]any](e, "actor")
	if nestedString(actor, "type") != "github.user" {
		t.Errorf("actor.type = %q, want github.user", nestedString(actor, "type"))
	}
	if nestedString(actor, "id") != "alice" {
		t.Errorf("actor.id = %q, want alice", nestedString(actor, "id"))
	}

	subject, _ := field[map[string]any](e, "subject")
	if nestedString(subject, "type") != "github.branch_protection_rule" {
		t.Errorf("subject.type = %q, want github.branch_protection_rule", nestedString(subject, "type"))
	}
	if nestedString(subject, "id") != "myorg/myrepo:42" {
		t.Errorf("subject.id = %q, want myorg/myrepo:42", nestedString(subject, "id"))
	}

	meta, _ := field[map[string]any](e, "metadata")
	if nestedString(meta, "provider_action") != "created" {
		t.Errorf("metadata.provider_action = %q, want created", nestedString(meta, "provider_action"))
	}
	if nestedString(meta, "repo") != "myrepo" {
		t.Errorf("metadata.repo = %q, want myrepo", nestedString(meta, "repo"))
	}
	if nestedString(meta, "github_delivery_id") != "delivery-1" {
		t.Errorf("metadata.github_delivery_id = %q, want delivery-1", nestedString(meta, "github_delivery_id"))
	}
}

func TestMapBranchProtectionRuleEditedNormalizesToUpdated(t *testing.T) {
	payload := map[string]any{
		"action":     "edited",
		"rule":       map[string]any{"id": "1", "name": "main"},
		"repository": map[string]any{"name": "repo", "owner": map[string]any{"login": "org"}},
		"sender":     map[string]any{"login": "bob", "type": "User"},
	}

	result, err := Map("branch_protection_rule", "d2", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	eventType, _ := field[string](result.Events[0], "event_type")
	if eventType != "github.branch_protection_rule.updated" {
		t.Errorf("event_type = %q, want updated", eventType)
	}

	meta, _ := field[map[string]any](result.Events[0], "metadata")
	if nestedString(meta, "provider_action") != "edited" {
		t.Errorf("metadata.provider_action should preserve original action 'edited', got %q", nestedString(meta, "provider_action"))
	}
}

func TestMapBranchProtectionRuleUnsupportedAction(t *testing.T) {
	payload := map[string]any{
		"action":     "unlocked",
		"rule":       map[string]any{},
		"repository": map[string]any{"name": "repo", "owner": map[string]any{"login": "org"}},
		"sender":     map[string]any{"login": "alice", "type": "User"},
	}

	_, err := Map("branch_protection_rule", "d3", fixedTime, payload)
	if err == nil {
		t.Error("expected error for unsupported action, got nil")
	}
}

func TestMapMemberAdded(t *testing.T) {
	payload := map[string]any{
		"action": "added",
		"member": map[string]any{"login": "charlie"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}

	result, err := Map("member", "d4", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	e := result.Events[0]
	eventType, _ := field[string](e, "event_type")
	if eventType != "github.repo_member.added" {
		t.Errorf("event_type = %q, want github.repo_member.added", eventType)
	}

	subject, _ := field[map[string]any](e, "subject")
	if nestedString(subject, "id") != "org/repo:charlie" {
		t.Errorf("subject.id = %q, want org/repo:charlie", nestedString(subject, "id"))
	}

	meta, _ := field[map[string]any](e, "metadata")
	if nestedString(meta, "member_login") != "charlie" {
		t.Errorf("metadata.member_login = %q, want charlie", nestedString(meta, "member_login"))
	}
}

func TestMapMemberRemoved(t *testing.T) {
	payload := map[string]any{
		"action": "removed",
		"member": map[string]any{"login": "dave"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}

	result, err := Map("member", "d5", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	eventType, _ := field[string](result.Events[0], "event_type")
	if eventType != "github.repo_member.removed" {
		t.Errorf("event_type = %q, want github.repo_member.removed", eventType)
	}
}

func TestMapRepositoryEdited(t *testing.T) {
	payload := map[string]any{
		"action": "edited",
		"repository": map[string]any{
			"id":    "123",
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}

	result, err := Map("repository", "d6", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	e := result.Events[0]
	eventType, _ := field[string](e, "event_type")
	if eventType != "github.repository.updated" {
		t.Errorf("event_type = %q, want github.repository.updated", eventType)
	}

	subject, _ := field[map[string]any](e, "subject")
	if nestedString(subject, "id") != "org/repo" {
		t.Errorf("subject.id = %q, want org/repo", nestedString(subject, "id"))
	}

	meta, _ := field[map[string]any](e, "metadata")
	if nestedString(meta, "repository_id") != "123" {
		t.Errorf("metadata.repository_id = %q, want 123", nestedString(meta, "repository_id"))
	}
}

func TestMapUnknownEvent(t *testing.T) {
	_, err := Map("push", "d7", fixedTime, map[string]any{"action": "created"})
	if err == nil {
		t.Error("expected error for unknown event type, got nil")
	}
}

func TestActorMappingBot(t *testing.T) {
	payload := map[string]any{
		"action": "added",
		"member": map[string]any{"login": "bot-user"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{
			"login": "my-app[bot]",
			"type":  "Bot",
			"slug":  "my-app",
		},
	}

	result, err := Map("member", "d8", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	actor, _ := field[map[string]any](result.Events[0], "actor")
	if nestedString(actor, "type") != "github.app" {
		t.Errorf("actor.type = %q, want github.app", nestedString(actor, "type"))
	}
	if nestedString(actor, "id") != "my-app" {
		t.Errorf("actor.id = %q, want my-app", nestedString(actor, "id"))
	}
}

func TestActorMappingMissingSender(t *testing.T) {
	payload := map[string]any{
		"action": "added",
		"member": map[string]any{"login": "someone"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
	}

	result, err := Map("member", "d9", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	actor, _ := field[map[string]any](result.Events[0], "actor")
	if nestedString(actor, "type") != "system" {
		t.Errorf("actor.type = %q, want system", nestedString(actor, "type"))
	}
	if nestedString(actor, "id") != "unknown" {
		t.Errorf("actor.id = %q, want unknown", nestedString(actor, "id"))
	}
}

func TestOccurredAtIsUTC(t *testing.T) {
	payload := map[string]any{
		"action": "added",
		"member": map[string]any{"login": "someone"},
		"repository": map[string]any{
			"name":  "repo",
			"owner": map[string]any{"login": "org"},
		},
		"sender": map[string]any{"login": "alice", "type": "User"},
	}

	result, err := Map("member", "d10", fixedTime, payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	occurredAt, _ := field[string](result.Events[0], "occurred_at")
	if occurredAt != "2024-01-15T12:00:00Z" {
		t.Errorf("occurred_at = %q, want 2024-01-15T12:00:00Z", occurredAt)
	}
}
