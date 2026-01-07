package service

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"testing"
	"time"

	"chronicler/internal/storage/postgres"
)

func TestRootHash(t *testing.T) {
	prev := "sha256:prev"
	chain := "sha256:chain"
	got := RootHash(prev, chain)

	decoded, err := ParseHashBytes(got)
	if err != nil {
		t.Fatalf("ParseHashBytes returned error: %v", err)
	}
	if len(decoded) != 32 {
		t.Fatalf("unexpected hash length: %d", len(decoded))
	}
}

func TestParseHashBytesInvalid(t *testing.T) {
	_, err := ParseHashBytes("bad")
	if err == nil {
		t.Fatal("expected error for invalid hash format")
	}
}

func TestManifestJSON(t *testing.T) {
	job := postgres.ExportJob{
		RangeStart: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		RangeEnd:   time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
		Format:     "jsonl.gz",
	}
	payload, err := ManifestJSON("tenant_123", job, 2, 10, 11, "sha256:root", "sig", "key-1")
	if err != nil {
		t.Fatalf("ManifestJSON returned error: %v", err)
	}

	if len(payload) == 0 {
		t.Fatal("manifest JSON was empty")
	}
}

func TestSignRootHash(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(255 - i)
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	rootHashBytes := make([]byte, 32)
	for i := range rootHashBytes {
		rootHashBytes[i] = byte(i)
	}
	rootHash := "sha256:" + hex.EncodeToString(rootHashBytes)

	signature, err := SignRootHash(rootHash, privateKey)
	if err != nil {
		t.Fatalf("SignRootHash returned error: %v", err)
	}

	decoded, err := ParseHashBytes(rootHash)
	if err != nil {
		t.Fatalf("ParseHashBytes returned error: %v", err)
	}
	signatureBytes, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		t.Fatalf("signature was not valid base64: %v", err)
	}
	if !ed25519.Verify(privateKey.Public().(ed25519.PublicKey), decoded, signatureBytes) {
		t.Fatal("signature did not verify")
	}
}

func TestSignRootHashInvalidHash(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)

	_, err := SignRootHash("invalid", privateKey)
	if err == nil {
		t.Fatal("expected error for invalid hash format")
	}
}
