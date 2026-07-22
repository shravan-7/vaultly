// Package opaquetoken generates and hashes opaque tokens.
//
// An opaque token is a meaningless, high-entropy random secret used purely as a
// database lookup key — unlike a JWT, which is self-describing. Vaultly uses the
// same opaque-token construction for three flows (refresh, password-reset, and
// email-verification); they differ only in TTL and storage table.
//
// Construction: 32 cryptographically random bytes (256 bits of entropy). The
// plain token is hex-encoded for transport (HttpOnly cookie or email link) and
// never stored. Storage uses a SHA-256 hash of the raw bytes — not a slow
// password-hash like Argon2id/bcrypt, because these are high-entropy random
// secrets, not human-memorable passwords (see internal/pkg/password for those).
package opaquetoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

const tokenBytes = 32

// Token is a generated opaque token.
// Plain is safe to transmit; Hash is safe to store.
type Token struct {
	Plain     string    // hex-encoded, for transport (cookie / email link)
	Hash      string    // SHA-256 hex, for storage / lookup
	ExpiresAt time.Time // token expiration
}

// Generate creates a new opaque token with the given TTL.
func Generate(ttl time.Duration) (*Token, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}

	hash := sha256.Sum256(b)
	return &Token{
		Plain:     hex.EncodeToString(b),
		Hash:      hex.EncodeToString(hash[:]),
		ExpiresAt: time.Now().Add(ttl),
	}, nil
}

// Hash returns the storage hash for a plain token, enabling database lookup by
// hash rather than by the secret itself. It returns an error if the plain token
// is not valid hex (i.e. malformed); callers treat that the same as any other
// invalid token — uniform handling avoids a token-format oracle.
func Hash(plain string) (string, error) {
	b, err := hex.DecodeString(plain)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(b)
	return hex.EncodeToString(hash[:]), nil
}
