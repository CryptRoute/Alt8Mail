// Package connectorcrypto seals connector SMTP credentials at rest. The admin
// API writes the sealed value; the root Control service opens it to render
// Postfix SASL maps. Both processes therefore share one dedicated key file
// rather than either process's session or control secret material.
package connectorcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const keyContext = "|a8m-connector-v1"

// LoadKey returns an explicitly configured key, or the trimmed contents of a
// key file. An unreadable file is not fatal: callers can still manage
// connectors that do not use SMTP AUTH and surface a clear configuration error
// when a credential actually needs sealing.
func LoadKey(explicit, path string) string {
	if value := strings.TrimSpace(explicit); value != "" {
		return value
	}
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// Seal encrypts plaintext with AES-256-GCM. The key is derived with a domain
// separation string so this material can never be confused with another
// Alt8Mail encryption key.
func Seal(key, plaintext string) (string, error) {
	aead, err := aeadFor(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate connector secret nonce: %w", err)
	}
	out := aead.Seal(nonce, nonce, []byte(plaintext), []byte(keyContext))
	return base64.RawURLEncoding.EncodeToString(out), nil
}

// Open decrypts a value produced by Seal.
func Open(key, sealed string) (string, error) {
	aead, err := aeadFor(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(sealed))
	if err != nil {
		return "", fmt.Errorf("decode connector secret: %w", err)
	}
	if len(raw) < aead.NonceSize() {
		return "", errors.New("connector secret is truncated")
	}
	nonce, ciphertext := raw[:aead.NonceSize()], raw[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, []byte(keyContext))
	if err != nil {
		return "", errors.New("connector secret could not be opened; check the shared connector secret key")
	}
	return string(plain), nil
}

func aeadFor(key string) (cipher.AEAD, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, errors.New("connector secret storage is not configured")
	}
	if len(key) < 32 {
		return nil, errors.New("connector secret key must be at least 32 characters")
	}
	sum := sha256.Sum256([]byte(key + keyContext))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
