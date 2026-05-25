package mock

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	// cachedTestKeys holds the generated RSA keys for the lifetime of the process.
	// Keys are generated once on first use and reused across all test instances.
	cachedTestKeys *rsa.PrivateKey
	once           sync.Once
)

// generateTestKeys generates a 2048-bit RSA key pair for testing.
// This is run once per process using sync.Once.
func generateTestKeys() (*rsa.PrivateKey, error) {
	// Generate a 2048-bit RSA private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("failed to generate test RSA key: %w", err)
	}
	return privateKey, nil
}

// getTestKeys returns the cached test RSA keys, generating them on first use.
func getTestKeys() (*rsa.PrivateKey, error) {
	var initErr error
	once.Do(func() {
		cachedTestKeys, initErr = generateTestKeys()
	})
	return cachedTestKeys, initErr
}

// Manager is a mock JWT manager for testing.
// It uses RSA signing with auto-generated test keys.
type Manager struct {
	privateKey  *rsa.PrivateKey
	publicKey   *rsa.PublicKey
	issuer      string
	accessTTL   time.Duration
	nowFunc     func() time.Time
	validateErr error
	generateErr error
}

// NewManager creates a new mock JWT manager with auto-generated RSA test keys.
// Keys are generated once per process and cached for efficiency.
func NewManager() *Manager {
	privateKey, err := getTestKeys()
	if err != nil {
		panic(fmt.Sprintf("failed to initialize test keys: %v", err))
	}

	return &Manager{
		privateKey: privateKey,
		publicKey:  &privateKey.PublicKey,
		issuer:     "vaultly-test",
		accessTTL:  15 * time.Minute,
		nowFunc:    time.Now,
	}
}

// SetNow sets a custom time function for deterministic testing.
func (m *Manager) SetNow(now func() time.Time) {
	m.nowFunc = now
}

// SetAccessTTL sets a custom access token TTL.
func (m *Manager) SetAccessTTL(ttl time.Duration) {
	m.accessTTL = ttl
}

// SetValidateError sets an error to be returned on ValidateToken.
func (m *Manager) SetValidateError(err error) {
	m.validateErr = err
}

// SetGenerateError sets an error to be returned on GenerateAccessToken.
func (m *Manager) SetGenerateError(err error) {
	m.generateErr = err
}

// GenerateAccessToken creates a JWT access token using RSA signing.
func (m *Manager) GenerateAccessToken(userID uuid.UUID, refreshTokenID *uuid.UUID) (string, error) {
	if m.generateErr != nil {
		return "", m.generateErr
	}

	now := m.nowFunc()

	// Use MapClaims for flexibility with custom fields like rti
	claimMap := jwt.MapClaims{
		"sub": userID.String(),
		"iss": m.issuer,
		"iat": now.Unix(),
		"exp": now.Add(m.accessTTL).Unix(),
	}
	if refreshTokenID != nil {
		claimMap["rti"] = refreshTokenID.String()
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claimMap)
	return token.SignedString(m.privateKey)
}

// ValidateToken validates a JWT token string and returns the claims as MapClaims.
func (m *Manager) ValidateToken(tokenString string) (jwt.MapClaims, error) {
	if m.validateErr != nil {
		return nil, m.validateErr
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method is RS256
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return m.publicKey, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("invalid claims type")
	}

	return claims, nil
}

// MustParseClaims parses the JWT and returns the userID and optional refreshTokenID.
// Panics on error - useful for test setup.
func (m *Manager) MustParseClaims(tokenString string) (userID uuid.UUID, refreshTokenID *uuid.UUID) {
	claims, err := m.ValidateToken(tokenString)
	if err != nil {
		panic(fmt.Sprintf("failed to validate token: %v", err))
	}

	sub, ok := claims["sub"].(string)
	if !ok {
		panic("missing sub claim")
	}

	userID, err = uuid.Parse(sub)
	if err != nil {
		panic(fmt.Sprintf("invalid user ID in token: %v", err))
	}

	// Extract rti from claims
	if rtiStr, ok := claims["rti"].(string); ok && rtiStr != "" {
		rti, err := uuid.Parse(rtiStr)
		if err == nil {
			refreshTokenID = &rti
		}
	}

	return userID, refreshTokenID
}

// TokenTTL returns the configured access token TTL.
func (m *Manager) TokenTTL() time.Duration {
	return m.accessTTL
}
