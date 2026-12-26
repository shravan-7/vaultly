package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/service"
)

type anyToken struct{}

func (anyToken) ValidateToken(string) (*jwt.Claims, error) {
	c := jwt.NewClaims(uuid.New(), nil)
	c.ID, c.IssuedAt = uuid.NewString(), gojwt.NewNumericDate(time.Now())
	return c, nil
}

func (anyToken) Check(context.Context, uuid.UUID, uuid.UUID, time.Time, *uuid.UUID) (service.TokenCheck, error) {
	return service.TokenCheck{}, nil
}

// Every request has to end, but the live stream stays open for hours.
func TestSetup_OnlyTheLiveStreamHasNoDeadline(t *testing.T) {
	pass := func(next http.Handler) http.Handler { return next }
	var limited bool
	// Answers instead of the handlers, once a request has its context.
	look := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { _, limited = r.Context().Deadline() })
	}
	r, err := Setup(allHandlers(), Middleware{
		Auth: middleware.NewAuthMiddleware(anyToken{}, anyToken{}), Workspace: pass, Verified: pass,
		Reverified: pass, ManagerTwoFactor: pass, ManagerTwoFactorPath: pass, OwnerTwoFactor: pass,
	}, RateLimits{Auth: look, User: look}, zap.NewNop(), zap.NewNop(), nil, nil, false)
	require.NoError(t, err)

	for path, want := range map[string]bool{
		"/users/me": true, "/workspaces": true, "/vaults": true, "/events": false,
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1"+path, http.NoBody)
		req.Header.Set("Authorization", "Bearer x")
		limited = !want
		r.ServeHTTP(httptest.NewRecorder(), req)
		assert.Equal(t, want, limited, path)
	}
}
