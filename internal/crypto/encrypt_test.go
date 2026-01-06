package crypto

import (
	"bytes"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	dek := []byte("01234567890123456789012345678901")
	plaintext := []byte("payload")

	encrypted, err := EncryptPayload(plaintext, dek)
	if err != nil {
		t.Fatalf("EncryptPayload returned error: %v", err)
	}

	payloadBytes, err := MarshalEncryptedPayload(encrypted)
	if err != nil {
		t.Fatalf("MarshalEncryptedPayload returned error: %v", err)
	}

	parsed, err := UnmarshalEncryptedPayload(payloadBytes)
	if err != nil {
		t.Fatalf("UnmarshalEncryptedPayload returned error: %v", err)
	}

	decrypted, err := DecryptPayload(parsed, dek)
	if err != nil {
		t.Fatalf("DecryptPayload returned error: %v", err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("decrypt mismatch. got %s want %s", decrypted, plaintext)
	}
}

func TestDecryptPayloadRejectsAlg(t *testing.T) {
	dek := []byte("01234567890123456789012345678901")
	_, err := DecryptPayload(EncryptedPayload{Alg: "nope"}, dek)
	if err == nil {
		t.Fatal("expected error for unsupported alg")
	}
}
