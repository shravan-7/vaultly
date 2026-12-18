package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
)

// Service account tokens (Slice 8.1, ADR-065).

type serviceTokenStub struct {
	id     service.ServiceTokenIdentity
	err    error
	called bool
}

func (s *serviceTokenStub) Authenticate(_ context.Context, _ string) (service.ServiceTokenIdentity, error) {
	s.called = true
	return s.id, s.err
}

func serveTokenAuth(t *testing.T, mw *middleware.AuthMiddleware, bearer string) (*httptest.ResponseRecorder, context.Context) {
	t.Helper()
	var seen context.Context
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Context()
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/vaults", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	mw.RequireAuthOrServiceToken(nil)(next).ServeHTTP(rec, req)
	return rec, seen
}

// A working token puts its account on the context as the user, and itself
// beside it; the JWT validator is never asked.
func TestRequireAuthOrServiceToken_AcceptsToken(t *testing.T) {
	jwts := &tokenValidatorStub{err: errors.New("not a jwt")}
	id := service.ServiceTokenIdentity{TokenID: uuid.New(), ServiceAccountID: uuid.New(), WorkspaceID: uuid.New()}
	tokens := &serviceTokenStub{id: id}
	mw := middleware.NewAuthMiddleware(jwts, &revocationCheckerStub{}).WithServiceTokens(tokens)

	rec, ctx := serveTokenAuth(t, mw, "vlt_abc")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.False(t, jwts.called)
	userID, err := middleware.UserIDFromContext(ctx)
	require.NoError(t, err)
	assert.Equal(t, id.ServiceAccountID, userID)
	got, ok := middleware.ServiceTokenFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, id, got)
}

func TestRequireAuthOrServiceToken_RefusesBadToken(t *testing.T) {
	tokens := &serviceTokenStub{err: service.ErrInvalidServiceToken}
	mw := middleware.NewAuthMiddleware(&tokenValidatorStub{}, &revocationCheckerStub{}).WithServiceTokens(tokens)
	rec, _ := serveTokenAuth(t, mw, "vlt_revoked")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// A store failure is not the token's fault: 500, not 401.
	tokens.err = errors.New("db down")
	rec, _ = serveTokenAuth(t, mw, "vlt_any")
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

// RequireAuth (every route not built for tokens) never asks the token
// checker: a token there is just an invalid JWT.
func TestRequireAuth_RefusesServiceToken(t *testing.T) {
	tokens := &serviceTokenStub{id: service.ServiceTokenIdentity{ServiceAccountID: uuid.New()}}
	mw := middleware.NewAuthMiddleware(&tokenValidatorStub{err: errors.New("not a jwt")}, &revocationCheckerStub{}).WithServiceTokens(tokens)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/users/me", http.NoBody)
	req.Header.Set("Authorization", "Bearer vlt_abc")
	rec := httptest.NewRecorder()
	mw.RequireAuth()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.False(t, tokens.called)
}

func withTokenContext(r *http.Request, id service.ServiceTokenIdentity) *http.Request {
	ctx := middleware.WithUserID(r.Context(), id.ServiceAccountID)
	return r.WithContext(middleware.WithServiceToken(ctx, id))
}

// A token's workspace is its own: the header may be left out, and naming
// another workspace is refused before any lookup.
func TestRequireWorkspace_BindsTokenToItsWorkspace(t *testing.T) {
	id := service.ServiceTokenIdentity{TokenID: uuid.New(), ServiceAccountID: uuid.New(), WorkspaceID: uuid.New()}
	serve := func(header string) (*httptest.ResponseRecorder, *authorizerStub, *service.Actor) {
		authz := &authorizerStub{role: service.RoleReader}
		var actor *service.Actor
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a, ok := service.ActorFrom(r.Context()); ok {
				actor = &a
			}
			w.WriteHeader(http.StatusNoContent)
		})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/vaults", http.NoBody)
		if header != "" {
			req.Header.Set(middleware.HeaderWorkspaceID, header)
		}
		rec := httptest.NewRecorder()
		middleware.RequireWorkspace(authz, zap.NewNop())(next).ServeHTTP(rec, withTokenContext(req, id))
		return rec, authz, actor
	}

	rec, authz, actor := serve("")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, id.WorkspaceID, authz.gotW)
	require.NotNil(t, actor)
	require.NotNil(t, actor.TokenID)
	assert.Equal(t, id.TokenID, *actor.TokenID)

	rec, authz, _ = serve(id.WorkspaceID.String())
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, id.WorkspaceID, authz.gotW)

	rec, authz, _ = serve(uuid.NewString())
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, uuid.Nil, authz.gotW, "never looked up")
}

func TestPeopleOnly(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/share-links", http.NoBody)

	rec := httptest.NewRecorder()
	middleware.PeopleOnly(next).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code, "a person passes")

	rec = httptest.NewRecorder()
	middleware.PeopleOnly(next).ServeHTTP(rec, withTokenContext(req, service.ServiceTokenIdentity{TokenID: uuid.New()}))
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "forbidden", errorCode(t, rec))
}

func TestByPrincipal(t *testing.T) {
	mark := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Limit", name)
				next.ServeHTTP(w, r)
			})
		}
	}
	h := middleware.ByPrincipal(mark("people"), mark("tokens"))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/vaults", http.NoBody)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, "people", rec.Header().Get("X-Limit"))

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, withTokenContext(req, service.ServiceTokenIdentity{TokenID: uuid.New()}))
	assert.Equal(t, "tokens", rec.Header().Get("X-Limit"))
}

// Only refused tokens spend an IP's failure budget; over it, the IP's
// tokens are refused before the checker is asked (ADR-065).
func TestRequireAuthOrServiceToken_FailureBudget(t *testing.T) {
	stub := &serviceTokenStub{err: service.ErrInvalidServiceToken}
	mw := middleware.NewAuthMiddleware(&tokenValidatorStub{}, &revocationCheckerStub{}).WithServiceTokens(stub)
	budget := middleware.NewFailureBudget(newMemoryRateStore(), "token-fail", 2, time.Minute, zap.NewNop())
	h := mw.RequireAuthOrServiceToken(budget)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	serve := func(ip string) int {
		stub.called = false
		ctx := middleware.WithClientIP(t.Context(), ip)
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/vaults", http.NoBody)
		req.Header.Set("Authorization", "Bearer vlt_guess")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	assert.Equal(t, http.StatusUnauthorized, serve("203.0.113.1"))
	assert.Equal(t, http.StatusUnauthorized, serve("203.0.113.1"))
	assert.Equal(t, http.StatusTooManyRequests, serve("203.0.113.1"))
	assert.True(t, stub.called, "the refusal that spends the budget was looked up")
	assert.Equal(t, http.StatusTooManyRequests, serve("203.0.113.1"))
	assert.False(t, stub.called, "once over budget, nothing is looked up")
	assert.Equal(t, http.StatusUnauthorized, serve("198.51.100.7"), "other IPs keep theirs")

	// A working token spends nothing.
	ok := &serviceTokenStub{id: service.ServiceTokenIdentity{ServiceAccountID: uuid.New(), TokenID: uuid.New()}}
	okBudget := middleware.NewFailureBudget(newMemoryRateStore(), "token-fail", 1, time.Minute, zap.NewNop())
	okH := middleware.NewAuthMiddleware(&tokenValidatorStub{}, &revocationCheckerStub{}).WithServiceTokens(ok).RequireAuthOrServiceToken(okBudget)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
	)
	for range 3 {
		req := httptest.NewRequestWithContext(middleware.WithClientIP(t.Context(), "203.0.113.9"), http.MethodGet, "/vaults", http.NoBody)
		req.Header.Set("Authorization", "Bearer vlt_ok")
		rec := httptest.NewRecorder()
		okH.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
	}
}
