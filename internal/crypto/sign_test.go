package crypto

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestSignEd25519(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	message := []byte("message")

	signature, err := SignEd25519(message, privateKey)
	if err != nil {
		t.Fatalf("SignEd25519 returned error: %v", err)
	}

	decoded, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		t.Fatalf("signature was not valid base64: %v", err)
	}

	publicKey := privateKey.Public().(ed25519.PublicKey)
	if !ed25519.Verify(publicKey, message, decoded) {
		t.Fatal("signature did not verify")
	}
}

func TestSignEd25519RejectsBadKey(t *testing.T) {
	_, err := SignEd25519([]byte("message"), []byte("short"))
	if err == nil {
		t.Fatal("expected error for invalid key size")
	}
}
