package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
)

type EncryptedPayload struct {
	Version int    `json:"v"`
	Alg     string `json:"alg"`
	IV      string `json:"iv"`
	CT      string `json:"ct"`
	Tag     string `json:"tag"`
}

func EncryptPayload(plaintext []byte, dek []byte) (EncryptedPayload, error) {
	block, err := aes.NewCipher(dek)
	if err != nil {
		return EncryptedPayload{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return EncryptedPayload{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return EncryptedPayload{}, err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	if len(ciphertext) < gcm.Overhead() {
		return EncryptedPayload{}, errors.New("ciphertext too short")
	}
	tagStart := len(ciphertext) - gcm.Overhead()
	tag := ciphertext[tagStart:]
	ct := ciphertext[:tagStart]

	return EncryptedPayload{
		Version: 1,
		Alg:     "AES-256-GCM",
		IV:      base64.StdEncoding.EncodeToString(nonce),
		CT:      base64.StdEncoding.EncodeToString(ct),
		Tag:     base64.StdEncoding.EncodeToString(tag),
	}, nil
}

func DecryptPayload(payload EncryptedPayload, dek []byte) ([]byte, error) {
	if payload.Alg != "AES-256-GCM" {
		return nil, errors.New("unsupported alg")
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	iv, err := base64.StdEncoding.DecodeString(payload.IV)
	if err != nil {
		return nil, err
	}
	ct, err := base64.StdEncoding.DecodeString(payload.CT)
	if err != nil {
		return nil, err
	}
	tag, err := base64.StdEncoding.DecodeString(payload.Tag)
	if err != nil {
		return nil, err
	}
	ciphertext := append(ct, tag...)
	return gcm.Open(nil, iv, ciphertext, nil)
}

func MarshalEncryptedPayload(payload EncryptedPayload) ([]byte, error) {
	return json.Marshal(payload)
}

func UnmarshalEncryptedPayload(data []byte) (EncryptedPayload, error) {
	var payload EncryptedPayload
	return payload, json.Unmarshal(data, &payload)
}
