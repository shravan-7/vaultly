package jwt_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vaultjwt "github.com/shravan-7/vaultly/internal/pkg/jwt"
)

// These tests exercise the REAL *jwt.Manager directly — the crypto-bearing code
// that previously had zero coverage. The dead jwt/mock was a parallel real
// implementation (real RSA keys, divergent MapClaims return); per
// replace-don't-layer it is deleted, and the round-trip behavior is asserted
// here against the real type.

func mustGenerateKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return key
}

func b64PrivatePEM(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
}

func b64PublicPEM(t *testing.T, pub *rsa.PublicKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: der,
	}))
}

// managerConfig builds the narrow ManagerConfig for a test keypair + issuer,
// mirroring production wiring (base64-PEM keys decoded from config). Shared by
// newManager (happy path) and the weak-key rejection test, which asserts
// NewManager's error rather than the returned manager.
func managerConfig(t *testing.T, key *rsa.PrivateKey, issuer string) vaultjwt.ManagerConfig {
	t.Helper()
	return vaultjwt.ManagerConfig{
		PrivateKey: b64PrivatePEM(t, key),
		PublicKey:  b64PublicPEM(t, &key.PublicKey),
		Issuer:     issuer,
		AccessTTL:  15 * time.Minute,
	}
}

// newManager builds a *jwt.Manager over the given keypair + issuer for
// happy-path tests, failing the test if NewManager errors.
func newManager(t *testing.T, key *rsa.PrivateKey, issuer string) *vaultjwt.Manager {
	t.Helper()
	m, err := vaultjwt.NewManager(managerConfig(t, key, issuer))
	require.NoError(t, err)
	return m
}

func TestManager_RoundTrip(t *testing.T) {
	m := newManager(t, mustGenerateKey(t), "vaultly")

	userID := uuid.New()
	rti := uuid.New()

	token, err := m.GenerateAccessToken(userID, &rti)
	require.NoError(t, err)
	assert.NotEmpty(t, token)

	claims, err := m.ValidateToken(token)
	require.NoError(t, err)
	gotUserID, err := claims.UserID()
	require.NoError(t, err)
	assert.Equal(t, userID, gotUserID)
	// Identity rides on the standard `sub` claim, not a custom field.
	assert.Equal(t, userID.String(), claims.Subject)
	require.NotNil(t, claims.RefreshTokenID)
	assert.Equal(t, rti, *claims.RefreshTokenID)
}

// Every access token carries a unique UUID jti so it can be revoked
// individually (ADR-024, #45). Two tokens for the same user and session must
// still have distinct jtis, or revoking one (logout) would revoke both.
func TestManager_GenerateAccessToken_SetsUniqueJTI(t *testing.T) {
	m := newManager(t, mustGenerateKey(t), "vaultly")
	userID := uuid.New()

	first, err := m.GenerateAccessToken(userID, nil)
	require.NoError(t, err)
	second, err := m.GenerateAccessToken(userID, nil)
	require.NoError(t, err)

	c1, err := m.ValidateToken(first)
	require.NoError(t, err)
	c2, err := m.ValidateToken(second)
	require.NoError(t, err)

	jti1, err := c1.TokenID()
	require.NoError(t, err, "jti must be a UUID")
	jti2, err := c2.TokenID()
	require.NoError(t, err)
	assert.NotEqual(t, jti1, jti2, "each access token needs its own jti")
	require.NotNil(t, c1.IssuedAt, "iat is required for the per-user revocation cutoff")
}

// A token without a jti cannot be revoked individually, so TokenID reports an
// error the middleware turns into a 401 (ADR-024).
func TestClaims_TokenID_MissingJTI(t *testing.T) {
	_, err := vaultjwt.NewClaims(uuid.New(), nil).TokenID()
	assert.Error(t, err)
}

func TestManager_ValidateToken_RejectsMalformed(t *testing.T) {
	m := newManager(t, mustGenerateKey(t), "vaultly")
	_, err := m.ValidateToken("not-a-real-token")
	require.Error(t, err)
}

// D6: validation binds iss. Same keypair, different issuers — a token minted
// by the "other" issuer must be rejected by the "vaultly" validator.
func TestManager_ValidateToken_RejectsWrongIssuer(t *testing.T) {
	key := mustGenerateKey(t)
	vaultly := newManager(t, key, "vaultly")
	other := newManager(t, key, "some-other-issuer")

	token, err := other.GenerateAccessToken(uuid.New(), nil)
	require.NoError(t, err)

	_, err = vaultly.ValidateToken(token)
	require.Error(t, err, "token with a foreign iss must be rejected")
}

// Signature verification: a token signed by a different key must not validate,
// independent of iss.
func TestManager_ValidateToken_RejectsWrongKey(t *testing.T) {
	signer := newManager(t, mustGenerateKey(t), "vaultly")
	verifier := newManager(t, mustGenerateKey(t), "vaultly")

	token, err := signer.GenerateAccessToken(uuid.New(), nil)
	require.NoError(t, err)

	_, err = verifier.ValidateToken(token)
	require.Error(t, err)
}

// Alg-confusion defense: an HS256 token forged with the RSA public key bytes as
// the HMAC secret must be rejected — the validator accepts RS256 only.
func TestManager_ValidateToken_RejectsAlgConfusion(t *testing.T) {
	key := mustGenerateKey(t)
	m := newManager(t, key, "vaultly")

	pubBytes, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)

	now := time.Now()
	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": uuid.New().String(),
		"iss": "vaultly",
		"iat": now.Unix(),
		"exp": now.Add(15 * time.Minute).Unix(),
	}).SignedString(pubBytes)
	require.NoError(t, err)

	_, err = m.ValidateToken(forged)
	require.Error(t, err, "HS256-forged token must be rejected by the RS256-only validator")
}

// Weak keys must be rejected at startup: a 1024-bit RSA key is factorable and
// must never sign tokens. NewManager fails fast with ErrWeakRSAKey rather than
// silently accepting a known-bad configuration.
func TestManager_RejectsWeakRSAKey(t *testing.T) {
	//nolint:gosec // G403: deliberately generating a 1024-bit key to assert NewManager rejects it.
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)

	_, err = vaultjwt.NewManager(managerConfig(t, weak, "vaultly"))
	require.ErrorIs(t, err, vaultjwt.ErrWeakRSAKey)
}
