package crypto

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestPublicKeyEd25519(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)
	expected := base64.StdEncoding.EncodeToString(privateKey.Public().(ed25519.PublicKey))

	publicKey, err := PublicKeyEd25519(privateKey)
	if err != nil {
		t.Fatalf("PublicKeyEd25519 returned error: %v", err)
	}
	if publicKey != expected {
		t.Fatalf("expected public key %q, got %q", expected, publicKey)
	}
}

func TestPublicKeyEd25519RejectsBadKey(t *testing.T) {
	_, err := PublicKeyEd25519([]byte("short"))
	if err == nil {
		t.Fatal("expected error for short key")
	}
}
