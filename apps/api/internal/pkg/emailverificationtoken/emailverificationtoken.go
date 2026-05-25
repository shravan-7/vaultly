// Package emailverificationtoken generates and validates email verification tokens.
// Tokens are cryptographically random (32 bytes), hashed with SHA-256 for storage.
// SHA-256 is used (not bcrypt) because these tokens are high-entropy random strings,
// not human-memorable passwords.
package emailverificationtoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

var (
	// ErrInvalidToken is returned when token validation fails
	ErrInvalidToken = errors.New("invalid token")
)

// Token represents a generated email verification token
type Token struct {
	Plain     string    // Plain token (sent via email)
	Hash      string    // SHA-256 hash (stored in database)
	ExpiresAt time.Time // Token expiration time
}

// Generate creates a new email verification token with the specified TTL.
// The token is 32 random bytes (64 hex characters) for 256 bits of entropy.
func Generate(ttl time.Duration) (*Token, error) {
	// Generate 32 random bytes
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}

	// Plain token is hex-encoded for easy use in URLs
	plain := hex.EncodeToString(b)

	// Hash is SHA-256 for fast database lookup
	hash := sha256.Sum256(b)
	hashStr := hex.EncodeToString(hash[:])

	return &Token{
		Plain:     plain,
		Hash:      hashStr,
		ExpiresAt: time.Now().Add(ttl),
	}, nil
}

// Validate checks if a plain token matches the stored hash.
// Returns true if valid, false otherwise.
func Validate(plain, hash string) bool {
	// Decode the plain token from hex
	b, err := hex.DecodeString(plain)
	if err != nil {
		return false
	}

	// Compute SHA-256 hash
	computed := sha256.Sum256(b)
	computedStr := hex.EncodeToString(computed[:])

	// Constant-time comparison to prevent timing attacks
	return subtleConstantTimeCompare(computedStr, hash)
}

// subtleConstantTimeCompare compares two strings in constant time
// to prevent timing attacks. Returns true if they are equal.
func subtleConstantTimeCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}

	var result byte
	for i := range len(a) {
		result |= a[i] ^ b[i]
	}

	return result == 0
}
