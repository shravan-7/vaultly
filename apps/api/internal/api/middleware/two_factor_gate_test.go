package middleware_test

import (
	"context"
	"encoding/json"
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

func TestRequireManagerTwoFactor(t *testing.T) {
	plain := &userLookupStub{user: service.User{}}
	secured := &userLookupStub{user: service.User{EmailOTPEnabled: true}}
	for name, c := range map[string]struct {
		role       service.WorkspaceRole
		users      *userLookupStub
		wantStatus int
	}{
		"owner without":   {service.RoleOwner, plain, http.StatusForbidden},
		"admin without":   {service.RoleAdmin, plain, http.StatusForbidden},
		"admin with":      {service.RoleAdmin, secured, http.StatusNoContent},
		"member without":  {service.RoleMember, plain, http.StatusNoContent},
		"viewer without":  {service.RoleViewer, plain, http.StatusNoContent},
		"owner with TOTP": {service.RoleOwner, &userLookupStub{user: service.User{TOTPEnabled: true}}, http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
			h := middleware.RequireManagerTwoFactor(c.users, zap.NewNop())(next)
			ctx := middleware.WithUserID(context.Background(), uuid.New())
			ctx = middleware.WithWorkspaceScope(ctx, middleware.WorkspaceScope{ID: uuid.New(), Role: c.role})
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assert.Equal(t, c.wantStatus, rec.Code)
			if c.wantStatus == http.StatusForbidden {
				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				assert.Equal(t, "two_factor_required", body.Error.Code)
			}
		})
	}
}

// The gates use the user the token check read, and look up only one it didn't.
func TestGates_UseTheCheckedUser(t *testing.T) {
	id := uuid.New()
	secured := service.User{ID: id, EmailVerified: true, TOTPEnabled: true}
	for name, c := range map[string]struct {
		checked, stored service.User
		wantStatus      int
	}{
		"read with the token":    {secured, service.User{}, http.StatusNoContent},
		"not read":               {service.User{}, secured, http.StatusNoContent},
		"read, and not verified": {service.User{ID: id, TOTPEnabled: true}, secured, http.StatusForbidden},
		"read, without a factor": {service.User{ID: id, EmailVerified: true}, secured, http.StatusForbidden},
		"someone else was read":  {service.User{ID: uuid.New(), EmailVerified: true, TOTPEnabled: true}, service.User{}, http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			users := &userLookupStub{user: c.stored}
			auth := middleware.NewAuthMiddleware(&tokenValidatorStub{claims: accessClaims(id, uuid.New(), time.Now())},
				&revocationCheckerStub{user: c.checked})
			h := auth.RequireAuth()(middleware.RequireVerifiedEmail(users, zap.NewNop())(
				middleware.RequireOwnerTwoFactor(users, zap.NewNop())(
					http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))))
			assert.Equal(t, c.wantStatus, serveBearer(h).Code)
		})
	}
}
