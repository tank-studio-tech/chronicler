package service

import (
	"testing"
	"time"
)

func TestParseOccurredAtString(t *testing.T) {
	timestamp := "2024-01-02T03:04:05.000Z"
	event := map[string]any{"occurred_at": timestamp}

	parsed := parseOccurredAt(event)
	if parsed == nil {
		t.Fatal("expected parsed time")
	}

	expected, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		t.Fatalf("failed to parse expected timestamp: %v", err)
	}
	if !parsed.Equal(expected) {
		t.Fatalf("unexpected timestamp: %s", parsed.Format(time.RFC3339Nano))
	}
}

func TestParseOccurredAtJSONValue(t *testing.T) {
	when := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	event := map[string]any{"occurred_at": when}

	parsed := parseOccurredAt(event)
	if parsed == nil {
		t.Fatal("expected parsed time")
	}

	if !parsed.Equal(when) {
		t.Fatalf("unexpected parsed time: %s", parsed)
	}
}

func TestParseOccurredAtMissing(t *testing.T) {
	event := map[string]any{"event_type": "deploy"}
	if parseOccurredAt(event) != nil {
		t.Fatal("expected nil for missing occurred_at")
	}
}

func TestParseOccurredAtInvalid(t *testing.T) {
	event := map[string]any{"occurred_at": "not-a-time"}
	if parseOccurredAt(event) != nil {
		t.Fatal("expected nil for invalid timestamp")
	}
}
