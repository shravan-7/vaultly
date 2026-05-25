package refreshtoken

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/shravan-7/vaultly/internal/pkg/password"
)

const tokenBytes = 32

// Token represents a refresh token with its metadata
type Token struct {
	Plain     string
	Hash      string
	ExpiresAt time.Time
}

// Generate creates a new cryptographically random refresh token
func Generate(ttl time.Duration) (*Token, error) {
	// Generate 32 random bytes
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("failed to generate random bytes: %w", err)
	}

	// Encode to hex for the plain token (this is what we send to the client)
	plain := hex.EncodeToString(b)

	// Hash the token for storage (using bcrypt, same as passwords)
	hash, err := password.HashPassword(plain)
	if err != nil {
		return nil, fmt.Errorf("failed to hash token: %w", err)
	}

	return &Token{
		Plain:     plain,
		Hash:      hash,
		ExpiresAt: time.Now().Add(ttl),
	}, nil
}

// Validate checks if a plain token matches a hashed token
func Validate(plain, hash string) bool {
	return password.CheckPassword(plain, hash)
}
