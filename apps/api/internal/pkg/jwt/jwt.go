package jwt

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/config"
)

// Sentinel errors for token validation. The signing-method and generic
// invalid-token failures are static so callers can match them via errors.Is
// rather than receiving a fresh dynamic error each call.
var (
	errUnexpectedSigningMethod = errors.New("unexpected signing method")
	errInvalidToken            = errors.New("invalid token")
	// ErrWeakRSAKey is returned by NewManager when the configured private key is
	// smaller than minRSAKeyBits. It is exported so callers can distinguish a
	// key-strength violation from a malformed-key parse error at startup.
	ErrWeakRSAKey = errors.New("rsa private key is weaker than the 2048-bit minimum")
)

// minRSAKeyBits is the smallest RSA key the manager will accept. NIST SP 800-57
// rates 2048-bit RSA as acceptable through 2030; anything weaker is a known-bad
// configuration for a security product, so it is rejected at startup rather than
// silently accepted. The policy is documented in ADR-008 and ENV_VARS.md §3.4.
const minRSAKeyBits = 2048

// Claims represents the JWT claims structure
type Claims struct {
	UserID         uuid.UUID  `json:"sub"`
	RefreshTokenID *uuid.UUID `json:"rti,omitempty"` // Refresh token ID for rotation
	jwt.RegisteredClaims
}

// Manager handles JWT token generation and validation
type Manager struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	cfg        *config.Config
}

// NewManager creates a new JWT manager from config
func NewManager(cfg *config.Config) (*Manager, error) {
	// Decode base64-encoded private key
	privateKeyPEM, err := base64.StdEncoding.DecodeString(cfg.JWTPrivateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to decode private key: %w", err)
	}

	// Decode base64-encoded public key
	publicKeyPEM, err := base64.StdEncoding.DecodeString(cfg.JWTPublicKey)
	if err != nil {
		return nil, fmt.Errorf("failed to decode public key: %w", err)
	}

	// Parse RSA private key
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(privateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}

	// Reject weak keys at startup: a 1024-bit (or smaller) RSA key would
	// otherwise sign tokens just fine while being factorable. ENV_VARS.md §3.4
	// documents 2048-bit as the minimum; this makes it enforceable, not advisory.
	if privateKey.N.BitLen() < minRSAKeyBits {
		return nil, fmt.Errorf("%w: got %d bits", ErrWeakRSAKey, privateKey.N.BitLen())
	}

	// Parse RSA public key
	publicKey, err := jwt.ParseRSAPublicKeyFromPEM(publicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to parse public key: %w", err)
	}

	return &Manager{
		privateKey: privateKey,
		publicKey:  publicKey,
		cfg:        cfg,
	}, nil
}

// GenerateAccessToken creates a new JWT access token for a user
// Optionally accepts a refresh token ID to include in claims for rotation
func (m *Manager) GenerateAccessToken(userID uuid.UUID, refreshTokenID *uuid.UUID) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID:         userID,
		RefreshTokenID: refreshTokenID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.cfg.JWTIssuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.cfg.JWTAccessTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	return token.SignedString(m.privateKey)
}

// ValidateToken validates a JWT token string and returns the claims.
//
// Binding enforced: RS256 signing method + issuer (iss) must equal the
// configured JWTIssuer, matching what GenerateAccessToken writes. Expiry
// (exp) is validated by jwt/v5 by default.
func (m *Manager) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method is RS256
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("%w: %v", errUnexpectedSigningMethod, token.Header["alg"])
		}
		return m.publicKey, nil
	}, jwt.WithIssuer(m.cfg.JWTIssuer))
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errInvalidToken
}
