package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// RefreshSuccessorStore briefly keeps, per rotated-out refresh token, its
// successor sealed under a key only that old token can derive (ADR-037 §5).
// A Redis outage only loses the re-issue; the caller falls back to
// ErrRefreshTokenSuperseded.
type RefreshSuccessorStore interface {
	Put(ctx context.Context, oldTokenHash, sealed string, ttl time.Duration) error
	// Take returns the sealed successor and removes it in one step, or ""
	// when there is none: each successor is handed back at most once.
	Take(ctx context.Context, oldTokenHash string) (string, error)
}

// refreshSuccessor is what's kept: enough to hand the same token back.
type refreshSuccessor struct {
	ID        uuid.UUID `json:"id"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// successorCipher derives the AES key from the old token itself, so what's
// in Redis is useless to anyone who doesn't already hold that token: Redis
// alone can't be mined for live refresh tokens.
func successorCipher(oldPlainToken string) (*crypto.Cipher, error) {
	key := sha256.Sum256([]byte("vaultly/refresh-successor/v1:" + oldPlainToken))
	return crypto.NewCipher(key[:])
}

func sealSuccessor(oldPlainToken, oldTokenHash string, next *RefreshTokenData) (string, error) {
	c, err := successorCipher(oldPlainToken)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(refreshSuccessor{ID: next.ID, Token: next.Token, ExpiresAt: next.ExpiresAt})
	if err != nil {
		return "", err
	}
	return c.Seal(payload, []byte(oldTokenHash))
}

func openSuccessor(oldPlainToken, oldTokenHash, sealed string) (*RefreshTokenData, error) {
	c, err := successorCipher(oldPlainToken)
	if err != nil {
		return nil, err
	}
	payload, err := c.Open(sealed, []byte(oldTokenHash))
	if err != nil {
		return nil, fmt.Errorf("open refresh successor: %w", err)
	}
	var s refreshSuccessor
	if err := json.Unmarshal(payload, &s); err != nil {
		return nil, fmt.Errorf("decode refresh successor: %w", err)
	}
	return &RefreshTokenData{ID: s.ID, Token: s.Token, ExpiresAt: s.ExpiresAt}, nil
}
