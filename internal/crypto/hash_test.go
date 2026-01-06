package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func TestHashSHA256(t *testing.T) {
	data := []byte("hello")
	sum := sha256.Sum256(data)
	expected := "sha256:" + hex.EncodeToString(sum[:])

	if got := HashSHA256(data); got != expected {
		t.Fatalf("HashSHA256() = %s, want %s", got, expected)
	}
}

func TestChainHash(t *testing.T) {
	payloadHash := "sha256:payload"
	prev := "sha256:prev"
	receivedAt := time.Date(2024, 5, 3, 12, 30, 45, 123456789, time.UTC)

	input := payloadHash + "\n" + prev + "\n" + receivedAt.Format(time.RFC3339Nano)
	sum := sha256.Sum256([]byte(input))
	expected := "sha256:" + hex.EncodeToString(sum[:])

	if got := ChainHash(payloadHash, &prev, receivedAt); got != expected {
		t.Fatalf("ChainHash() = %s, want %s", got, expected)
	}
}
