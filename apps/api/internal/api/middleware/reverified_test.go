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
)

type reverifyStub struct {
	recent bool
	err    error
	gotRTI *uuid.UUID
}

func (s *reverifyStub) Recent(_ context.Context, _ uuid.UUID, rti *uuid.UUID) (bool, error) {
	s.gotRTI = rti
	return s.recent, s.err
}

func TestRequireRecentVerification(t *testing.T) {
	for name, c := range map[string]struct {
		stub       *reverifyStub
		authed     bool
		wantStatus int
		wantCode   string
	}{
		"recent":        {&reverifyStub{recent: true}, true, http.StatusNoContent, ""},
		"not recent":    {&reverifyStub{}, true, http.StatusForbidden, "reverification_required"},
		"store failure": {&reverifyStub{err: errors.New("redis down")}, true, http.StatusInternalServerError, "internal_error"},
		"not signed in": {&reverifyStub{recent: true}, false, http.StatusUnauthorized, "unauthorized"},
	} {
		t.Run(name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
			h := middleware.RequireRecentVerification(c.stub, zap.NewNop())(next)
			req := httptest.NewRequestWithContext(context.Background(), http.MethodDelete, "/", nil)
			rti := uuid.New()
			if c.authed {
				ctx := middleware.WithRefreshTokenID(middleware.WithUserID(req.Context(), uuid.New()), rti)
				req = req.WithContext(ctx)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assert.Equal(t, c.wantStatus, rec.Code)
			if c.authed {
				require.NotNil(t, c.stub.gotRTI, "the session is passed on")
				assert.Equal(t, rti, *c.stub.gotRTI)
			}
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
