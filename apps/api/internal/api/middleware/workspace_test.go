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

type authorizerStub struct {
	err           error
	role          service.WorkspaceRole
	gotUser, gotW uuid.UUID
}

func (a *authorizerStub) Authorize(_ context.Context, userID, workspaceID uuid.UUID) (service.Workspace, error) {
	a.gotUser, a.gotW = userID, workspaceID
	return service.Workspace{ID: workspaceID, Role: a.role}, a.err
}

func serveWorkspace(t *testing.T, authz middleware.WorkspaceAuthorizer, header string, withUser bool) (*httptest.ResponseRecorder, *middleware.WorkspaceScope) {
	t.Helper()
	var seen *middleware.WorkspaceScope
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No require here: it must run on the test goroutine.
		if scope, err := middleware.WorkspaceScopeFromContext(r.Context()); err == nil {
			seen = &scope
		}
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/vaults", http.NoBody)
	if header != "" {
		req.Header.Set(middleware.HeaderWorkspaceID, header)
	}
	if withUser {
		req = req.WithContext(middleware.WithUserID(req.Context(), uuid.New()))
	}
	rec := httptest.NewRecorder()
	middleware.RequireWorkspace(authz, zap.NewNop())(next).ServeHTTP(rec, req)
	return rec, seen
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	return env.Error.Code
}

// The scope carries the caller's role from their membership (ADR-041).
func TestRequireWorkspace_InjectsVerifiedScope(t *testing.T) {
	authz := &authorizerStub{role: service.RoleViewer}
	id := uuid.New()
	rec, scope := serveWorkspace(t, authz, id.String(), true)

	require.Equal(t, http.StatusNoContent, rec.Code)
	require.NotNil(t, scope)
	assert.Equal(t, id, scope.ID)
	assert.Equal(t, service.RoleViewer, scope.Role)
	assert.Equal(t, id, authz.gotW, "the header's workspace is the one authorized")
}

func TestRequireWorkspace_Rejections(t *testing.T) {
	cases := []struct {
		name     string
		header   string
		withUser bool
		authzErr error
		status   int
		code     string
	}{
		{"missing header", "", true, nil, http.StatusBadRequest, "bad_request"},
		{"malformed header", "not-a-uuid", true, nil, http.StatusBadRequest, "bad_request"},
		{"no authenticated user", uuid.NewString(), false, nil, http.StatusUnauthorized, "unauthorized"},
		{"unknown workspace", uuid.NewString(), true, service.ErrWorkspaceNotFound, http.StatusNotFound, "not_found"},
		{"someone else's workspace", uuid.NewString(), true, service.ErrWorkspaceForbidden, http.StatusForbidden, "workspace_access_denied"},
		{"store failure", uuid.NewString(), true, errors.New("db down"), http.StatusInternalServerError, "internal_error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, scope := serveWorkspace(t, &authorizerStub{err: tc.authzErr}, tc.header, tc.withUser)
			assert.Equal(t, tc.status, rec.Code)
			assert.Equal(t, tc.code, errorCode(t, rec))
			assert.Nil(t, scope, "the handler must not run")
		})
	}
}

func TestWorkspaceScopeFromContext_MissingIsAnError(t *testing.T) {
	_, err := middleware.WorkspaceScopeFromContext(context.Background())
	require.Error(t, err)
}
