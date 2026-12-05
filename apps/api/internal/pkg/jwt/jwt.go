package jwt

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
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

// Claims represents the JWT claims structure.
//
// The user identity is the standard `sub` claim (RegisteredClaims.Subject),
// carrying the user's UUID as a string — RFC 7519-conformant and wire-
// compatible with the prior layout. Parse it into a typed UUID via UserID.
//
// There is intentionally no UserID field: an earlier `UserID uuid.UUID
// json:"sub"` was doubly-tagged with RegisteredClaims.Subject (also `sub`).
// Go promotes the embedded field, but the explicit field shadowed it for that
// JSON key, so Subject was never serialized and the `Subject:` assignment in
// GenerateAccessToken was dead code. Carrying identity on the standard claim
// removes the collision and the dead write.
type Claims struct {
	RefreshTokenID *uuid.UUID `json:"rti,omitempty"` // Refresh token ID for rotation
	jwt.RegisteredClaims
}

// UserID parses the standard `sub` claim into the user's UUID. A token that
// passes ValidateToken always carries a UUID subject, so a parse error here
// indicates a malformed token rather than normal control flow.
func (c *Claims) UserID() (uuid.UUID, error) {
	return uuid.Parse(c.Subject)
}

// errMissingJTI is returned by TokenID for a token without a jti claim.
var errMissingJTI = errors.New("token has no jti")

// TokenID parses the standard `jti` claim into the token's UUID. Every token
// GenerateAccessToken mints carries one, so an access token can be revoked
// individually (ADR-024). A missing or non-UUID jti is an error; the auth
// middleware rejects such a token, because it could never be revoked.
func (c *Claims) TokenID() (uuid.UUID, error) {
	if c.ID == "" {
		return uuid.Nil, errMissingJTI
	}
	return uuid.Parse(c.ID)
}

// NewClaims builds a Claims carrying the user identity on the standard `sub`
// claim, plus the optional refresh-token id used for rotation. It sets only
// identity — not iss/iat/exp, which the manager adds at signing time — so it is
// the shape a validator returns and the shape test stubs hand to consumers,
// without those callers reaching into the embedded jwt.RegisteredClaims.
func NewClaims(userID uuid.UUID, refreshTokenID *uuid.UUID) *Claims {
	return &Claims{
		RefreshTokenID: refreshTokenID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: userID.String(),
		},
	}
}

// ManagerConfig carries only the inputs the JWT manager needs: the base64-PEM
// RSA keypair, the issuer bound into both minted and validated tokens, and the
// access-token lifetime. NewManager previously took the whole *config.Config
// and retained it, leaving the signer able to reach VaultMasterKey,
// DatabaseURL, Argon2 params, and other unrelated secrets. Taking a narrow
// value here removes that surface: the manager physically cannot reference
// config it never uses (Interface Segregation; least privilege at the seam).
type ManagerConfig struct {
	PrivateKey string // base64-PEM RSA private key, used to sign tokens
	PublicKey  string // base64-PEM RSA public key, used to validate tokens
	Issuer     string // `iss` claim written on mint and enforced on validate
	AccessTTL  time.Duration
}

// Manager handles JWT token generation and validation
type Manager struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	issuer     string
	accessTTL  time.Duration
}

// NewManager creates a new JWT manager from the narrow ManagerConfig: it decodes
// and parses the RSA keypair, rejects keys weaker than minRSAKeyBits, and stores
// only the issuer + access TTL alongside the parsed keys.
func NewManager(cfg ManagerConfig) (*Manager, error) {
	// Decode base64-encoded private key
	privateKeyPEM, err := base64.StdEncoding.DecodeString(cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to decode private key: %w", err)
	}

	// Decode base64-encoded public key
	publicKeyPEM, err := base64.StdEncoding.DecodeString(cfg.PublicKey)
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
		issuer:     cfg.Issuer,
		accessTTL:  cfg.AccessTTL,
	}, nil
}

// GenerateAccessToken creates a new JWT access token for a user
// Optionally accepts a refresh token ID to include in claims for rotation.
// Each token gets a fresh random UUID jti so it can be revoked on its own
// (ADR-024).
func (m *Manager) GenerateAccessToken(userID uuid.UUID, refreshTokenID *uuid.UUID) (string, error) {
	now := time.Now()
	claims := Claims{
		RefreshTokenID: refreshTokenID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			Issuer:    m.issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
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
	}, jwt.WithIssuer(m.issuer))
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errInvalidToken
}
