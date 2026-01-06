package crypto

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
)

func SignEd25519(message []byte, privateKey []byte) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", errors.New("invalid ed25519 private key size")
	}
	signature := ed25519.Sign(ed25519.PrivateKey(privateKey), message)
	return base64.StdEncoding.EncodeToString(signature), nil
}
