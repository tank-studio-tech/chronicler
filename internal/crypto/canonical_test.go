package crypto

import (
	"encoding/json"
	"testing"
)

func TestCanonicalJSONSortsKeys(t *testing.T) {
	input := map[string]any{
		"beta":  2,
		"alpha": 1,
		"items": []any{
			map[string]any{"z": true, "a": "value"},
			"next",
		},
	}

	encoded, err := CanonicalJSON(input)
	if err != nil {
		t.Fatalf("CanonicalJSON returned error: %v", err)
	}

	expected := `{"alpha":1,"beta":2,"items":[{"a":"value","z":true},"next"]}`
	if string(encoded) != expected {
		t.Fatalf("unexpected canonical JSON. got %s want %s", string(encoded), expected)
	}
}

func TestCanonicalJSONMatchesStandardEncoding(t *testing.T) {
	input := map[string]any{
		"alpha": 1,
		"beta":  2,
	}

	encoded, err := CanonicalJSON(input)
	if err != nil {
		t.Fatalf("CanonicalJSON returned error: %v", err)
	}

	standard, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("json.Marshal returned error: %v", err)
	}

	if string(encoded) != string(standard) {
		t.Fatalf("canonical json mismatch. got %s want %s", string(encoded), string(standard))
	}
}
