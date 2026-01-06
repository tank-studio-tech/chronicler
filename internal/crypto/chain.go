package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

func ChainHash(payloadHash string, prevChain *string, receivedAt time.Time) string {
	prev := ""
	if prevChain != nil {
		prev = *prevChain
	}
	input := fmt.Sprintf("%s\n%s\n%s", payloadHash, prev, receivedAt.UTC().Format(time.RFC3339Nano))
	result := sha256.Sum256([]byte(input))
	return "sha256:" + hex.EncodeToString(result[:])
}
