package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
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

func requireAuthRouter(am *middleware.AuthMiddleware) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", am.RequireAuth(), func(c *gin.Context) {
		uid, _ := middleware.GetUserID(c)
		c.JSON(http.StatusOK, gin.H{"user_id": uid.String()})
	})
	return r
}

func TestRequireAuth_ValidToken_SetsUserID(t *testing.T) {
	userID := uuid.New()
	am := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: &jwt.Claims{UserID: userID}})
	r := requireAuthRouter(am)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer any-token")
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), userID.String())
}

func TestRequireAuth_MissingHeader_Unauthorized(t *testing.T) {
	r := requireAuthRouter(middleware.NewAuthMiddleware(&tokenValidatorStub{}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAuth_MalformedHeader_Unauthorized(t *testing.T) {
	r := requireAuthRouter(middleware.NewAuthMiddleware(&tokenValidatorStub{}))
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "NotBearer token")
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRequireAuth_InvalidToken_Unauthorized(t *testing.T) {
	stub := &tokenValidatorStub{err: errors.New("invalid")}
	r := requireAuthRouter(middleware.NewAuthMiddleware(stub))
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer any-token")
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.True(t, stub.called, "validator must be consulted before rejecting")
}
