package crypto

import (
	"crypto/sha256"
	"encoding/hex"
)

func HashSHA256(data []byte) string {
	hash := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(hash[:])
}
