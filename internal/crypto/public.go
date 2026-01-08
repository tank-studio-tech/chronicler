package crypto

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
)

func PublicKeyEd25519(privateKey []byte) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", errors.New("invalid ed25519 private key size")
	}
	publicKey := ed25519.PrivateKey(privateKey).Public().(ed25519.PublicKey)
	return base64.StdEncoding.EncodeToString(publicKey), nil
}
