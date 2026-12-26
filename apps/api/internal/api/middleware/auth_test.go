package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/service"
)

// tokenValidatorStub is a policy-free stub for middleware.TokenValidator: it
// returns the claims/error it was handed, exercising the seam with no crypto.
// This is the second adapter (production *jwt.Manager + this stub) that
// justifies the port under seam discipline.
type tokenValidatorStub struct {
	claims *jwt.Claims
	err    error
	called bool
}

func (s *tokenValidatorStub) ValidateToken(string) (*jwt.Claims, error) {
	s.called = true
	return s.claims, s.err
}

// revocationCheckerStub is a canned middleware.RevocationChecker that records
// what it was asked, so tests can assert the middleware passed the token's
// jti / subject / iat through.
type revocationCheckerStub struct {
	revoked bool
	user    service.User
	err     error

	called   bool
	jti      uuid.UUID
	userID   uuid.UUID
	issuedAt time.Time
}

func (s *revocationCheckerStub) Check(_ context.Context, jti, userID uuid.UUID, issuedAt time.Time, _ *uuid.UUID) (service.TokenCheck, error) {
	s.called = true
	s.jti, s.userID, s.issuedAt = jti, userID, issuedAt
	return service.TokenCheck{Revoked: s.revoked, User: s.user}, s.err
}

// accessClaims builds the claims a real access token carries: identity plus a
// jti and iat, which the revocation check requires.
func accessClaims(userID, jti uuid.UUID, issuedAt time.Time) *jwt.Claims {
	c := jwt.NewClaims(userID, nil)
	c.ID = jti.String()
	c.IssuedAt = gojwt.NewNumericDate(issuedAt)
	return c
}

// requireAuthHandler mounts the auth middleware over a handler that echoes the
// injected user id, so a test can assert the middleware set it (or rejected the
// request) by inspecting the response.
func requireAuthHandler(am *middleware.AuthMiddleware) http.Handler {
	r := chi.NewRouter()
	r.With(am.RequireAuth()).Get("/protected", func(w http.ResponseWriter, r *http.Request) {
		uid, _ := middleware.UserIDFromContext(r.Context())
		_, _ = w.Write([]byte(`{"user_id":"` + uid.String() + `"}`))
	})
	return r
}

// serveBearer sends GET /protected with a bearer token through h.
func serveBearer(h http.Handler) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer any-token")
	h.ServeHTTP(w, req)
	return w
}

func TestRequireAuth_ValidToken_SetsUserID(t *testing.T) {
	userID, jti := uuid.New(), uuid.New()
	iat := time.Now().Truncate(time.Second)
	checker := &revocationCheckerStub{}
	am := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: accessClaims(userID, jti, iat)}, checker)

	w := serveBearer(requireAuthHandler(am))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), userID.String())
	require.True(t, checker.called, "every valid token must pass the revocation check")
	assert.Equal(t, jti, checker.jti)
	assert.Equal(t, userID, checker.userID)
	assert.True(t, iat.Equal(checker.issuedAt), "the token's iat feeds the per-user cutoff")
}

func TestRequireAuth_MissingHeader_Unauthorized(t *testing.T) {
	h := requireAuthHandler(middleware.NewAuthMiddleware(&tokenValidatorStub{}, &revocationCheckerStub{}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAuth_MalformedHeader_Unauthorized(t *testing.T) {
	h := requireAuthHandler(middleware.NewAuthMiddleware(&tokenValidatorStub{}, &revocationCheckerStub{}))
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "NotBearer token")
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAuth_InvalidToken_Unauthorized(t *testing.T) {
	stub := &tokenValidatorStub{err: errors.New("invalid")}
	checker := &revocationCheckerStub{}
	w := serveBearer(requireAuthHandler(middleware.NewAuthMiddleware(stub, checker)))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.True(t, stub.called, "validator must be consulted before rejecting")
	assert.False(t, checker.called, "an invalid signature is rejected before any store lookup")
}

// A revoked token (logout / password change) is rejected even though its
// signature and exp are still valid (#45).
func TestRequireAuth_RevokedToken_Unauthorized(t *testing.T) {
	claims := accessClaims(uuid.New(), uuid.New(), time.Now())
	am := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: claims}, &revocationCheckerStub{revoked: true})

	w := serveBearer(requireAuthHandler(am))

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.NotContains(t, w.Body.String(), "user_id", "the protected handler must not run")
}

// A token without a jti or iat could never be revoked, so it is refused
// outright. Tokens minted before the jti rollout hit this once; the client's
// 401 → refresh path re-issues them.
func TestRequireAuth_UnrevocableToken_Unauthorized(t *testing.T) {
	noJTI := jwt.NewClaims(uuid.New(), nil)
	noJTI.IssuedAt = gojwt.NewNumericDate(time.Now())

	noIAT := jwt.NewClaims(uuid.New(), nil)
	noIAT.ID = uuid.NewString()

	badJTI := accessClaims(uuid.New(), uuid.New(), time.Now())
	badJTI.ID = "not-a-uuid"

	for name, claims := range map[string]*jwt.Claims{"missing jti": noJTI, "missing iat": noIAT, "non-uuid jti": badJTI} {
		t.Run(name, func(t *testing.T) {
			checker := &revocationCheckerStub{}
			am := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: claims}, checker)
			w := serveBearer(requireAuthHandler(am))
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.False(t, checker.called)
		})
	}
}

// If the revocation store is unreachable the request fails closed. It returns
// 500, not 401: the token is not known to be bad, and a 401 would push the web
// client into a refresh (and, on the refresh's own failure, a logout) over a
// transient outage.
func TestRequireAuth_RevocationCheckError_FailsClosedWith500(t *testing.T) {
	claims := accessClaims(uuid.New(), uuid.New(), time.Now())
	am := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: claims},
		&revocationCheckerStub{err: errors.New("db down")})

	w := serveBearer(requireAuthHandler(am))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.NotContains(t, w.Body.String(), "user_id", "the protected handler must not run")
	assert.NotContains(t, w.Body.String(), "db down", "internal error detail must not leak")
}
