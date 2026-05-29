package refreshtoken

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

const tokenBytes = 32

// Token represents a refresh token with its metadata
type Token struct {
	Plain     string    // Plain token (sent via HttpOnly cookie)
	Hash      string    // SHA-256 hash (stored in database)
	ExpiresAt time.Time // Token expiration time
}

// Generate creates a new cryptographically random refresh token
// Uses SHA-256 for hashing (deterministic) to enable database lookups by hash
func Generate(ttl time.Duration) (*Token, error) {
	// Generate 32 random bytes (256 bits of entropy)
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}

	// Plain token is hex-encoded for the cookie
	plain := hex.EncodeToString(b)

	// Hash is SHA-256 of the raw bytes (deterministic for database lookup)
	hash := sha256.Sum256(b)
	hashStr := hex.EncodeToString(hash[:])

	return &Token{
		Plain:     plain,
		Hash:      hashStr,
		ExpiresAt: time.Now().Add(ttl),
	}, nil
}

// Validate checks if a plain token matches a stored hash
// Returns true if valid, false otherwise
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

// HashToken hashes a plain refresh token for database lookup
// This is deterministic - same token always produces same hash
func HashToken(plain string) (string, error) {
	// Decode the plain token from hex
	b, err := hex.DecodeString(plain)
	if err != nil {
		return "", err
	}

	// Compute SHA-256 hash
	hash := sha256.Sum256(b)
	return hex.EncodeToString(hash[:]), nil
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
