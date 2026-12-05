// Package crypto encrypts secret values at rest with AES-256-GCM
// (SECURITY.md §2, ADR-010).
//
// A sealed value is stored as base64(nonce || ciphertext || tag): a fresh
// 12-byte nonce from crypto/rand per call, prepended so both live in one TEXT
// column. Every value is sealed with associated data that names what it
// belongs to (for secrets, the secret's id). GCM authenticates that binding,
// so a ciphertext copied into another row fails to open there instead of
// silently decrypting as the wrong secret (ADR-032).
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// KeySize is the AES-256 key length in bytes.
const KeySize = 32

var (
	// ErrInvalidKey means the master key is not 32 bytes (64 hex characters).
	ErrInvalidKey = errors.New("master key must be 32 bytes, hex-encoded as 64 characters")
	// ErrDecrypt means a sealed value failed to open: it was tampered with,
	// truncated, bound to different associated data, or sealed under another
	// key. Deliberately one error for all of these, so callers can't tell
	// which.
	ErrDecrypt = errors.New("decrypt: message authentication failed")
)

// Cipher seals and opens values under one master key. It is safe for
// concurrent use.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher returns a Cipher for a raw 32-byte key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// ParseKey decodes a hex master key (VAULT_MASTER_KEY) into its 32 bytes.
func ParseKey(hexKey string) ([]byte, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil || len(key) != KeySize {
		return nil, ErrInvalidKey
	}
	return key, nil
}

// NewCipherFromHex returns a Cipher for a hex-encoded master key.
func NewCipherFromHex(hexKey string) (*Cipher, error) {
	key, err := ParseKey(hexKey)
	if err != nil {
		return nil, err
	}
	return NewCipher(key)
}

// Seal encrypts plaintext bound to associatedData and returns
// base64(nonce || ciphertext).
func (c *Cipher) Seal(plaintext, associatedData []byte) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, plaintext, associatedData)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Open reverses Seal. It returns ErrDecrypt for any value that doesn't
// authenticate under this key and associatedData.
func (c *Cipher) Open(encoded string, associatedData []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrDecrypt
	}
	n := c.aead.NonceSize()
	if len(raw) < n+c.aead.Overhead() {
		return nil, ErrDecrypt
	}
	plaintext, err := c.aead.Open(nil, raw[:n], raw[n:], associatedData)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}
