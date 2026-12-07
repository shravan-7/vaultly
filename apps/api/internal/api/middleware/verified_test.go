package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
)

type userLookupStub struct {
	user service.User
	err  error
}

func (u *userLookupStub) GetUserByID(context.Context, uuid.UUID) (service.User, error) {
	return u.user, u.err
}

func TestRequireVerifiedEmail(t *testing.T) {
	for name, c := range map[string]struct {
		lookup     *userLookupStub
		authed     bool
		wantStatus int
		wantCode   string
	}{
		"verified":      {&userLookupStub{user: service.User{EmailVerified: true}}, true, http.StatusNoContent, ""},
		"unverified":    {&userLookupStub{}, true, http.StatusForbidden, "email_not_verified"},
		"no user":       {&userLookupStub{err: service.ErrUserNotFound}, true, http.StatusUnauthorized, "unauthorized"},
		"store failure": {&userLookupStub{err: errors.New("db down")}, true, http.StatusInternalServerError, "internal_error"},
		"not signed in": {&userLookupStub{}, false, http.StatusUnauthorized, "unauthorized"},
	} {
		t.Run(name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
			h := middleware.RequireVerifiedEmail(c.lookup, zap.NewNop())(next)
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
			if c.authed {
				req = req.WithContext(middleware.WithUserID(req.Context(), uuid.New()))
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assert.Equal(t, c.wantStatus, rec.Code)
			if c.wantCode != "" {
				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				assert.Equal(t, c.wantCode, body.Error.Code)
			}
		})
	}
}
