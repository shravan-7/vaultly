package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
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

func TestRequireAuth_ValidToken_SetsUserID(t *testing.T) {
	userID := uuid.New()
	am := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: jwt.NewClaims(userID, nil)})
	h := requireAuthHandler(am)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer any-token")
	h.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), userID.String())
}

func TestRequireAuth_MissingHeader_Unauthorized(t *testing.T) {
	h := requireAuthHandler(middleware.NewAuthMiddleware(&tokenValidatorStub{}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAuth_MalformedHeader_Unauthorized(t *testing.T) {
	h := requireAuthHandler(middleware.NewAuthMiddleware(&tokenValidatorStub{}))
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "NotBearer token")
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAuth_InvalidToken_Unauthorized(t *testing.T) {
	stub := &tokenValidatorStub{err: errors.New("invalid")}
	h := requireAuthHandler(middleware.NewAuthMiddleware(stub))
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer any-token")
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.True(t, stub.called, "validator must be consulted before rejecting")
}
