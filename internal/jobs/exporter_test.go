package jobs

import (
	"bytes"
	"compress/gzip"
	"testing"
	"time"

	"chronicler/internal/storage/postgres"
)

func TestExportBytesDeterministic(t *testing.T) {
	occurred := time.Date(2024, 4, 2, 12, 30, 0, 0, time.UTC)
	source := "system-a"
	prevHash := "sha256:prev"
	payloadOne := `{"event_type":"one"}`
	payloadTwo := `{"event_type":"two"}`
	entries := []postgres.LedgerEntry{
		{
			Seq:           1,
			EventID:       "evt_1",
			ReceivedAt:    time.Date(2024, 4, 2, 12, 31, 0, 0, time.UTC),
			OccurredAt:    &occurred,
			SourceSystem:  &source,
			PayloadHash:   "sha256:payload1",
			PrevChainHash: nil,
			ChainHash:     "sha256:chain1",
			PayloadPtr:    "s3://bucket/payload1",
			PayloadSize:   len(payloadOne),
		},
		{
			Seq:           2,
			EventID:       "evt_2",
			ReceivedAt:    time.Date(2024, 4, 2, 12, 32, 0, 0, time.UTC),
			OccurredAt:    nil,
			SourceSystem:  nil,
			PayloadHash:   "sha256:payload2",
			PrevChainHash: &prevHash,
			ChainHash:     "sha256:chain2",
			PayloadPtr:    "s3://bucket/payload2",
			PayloadSize:   len(payloadTwo),
		},
	}

	first := renderExportBytes(t, entries, []string{payloadOne, payloadTwo})
	second := renderExportBytes(t, entries, []string{payloadOne, payloadTwo})

	if !bytes.Equal(first, second) {
		t.Fatalf("expected deterministic export bytes to match")
	}
}

func renderExportBytes(t *testing.T, entries []postgres.LedgerEntry, payloads []string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := newDeterministicGzipWriter(&buffer)
	for index, entry := range entries {
		if err := writeExportLine(writer, entry, payloads[index]); err != nil {
			t.Fatalf("writeExportLine: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	if _, err := gzip.NewReader(bytes.NewReader(buffer.Bytes())); err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	return buffer.Bytes()
}
