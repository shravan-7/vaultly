package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// HeaderWorkspaceID names the workspace a workspace-scoped request acts in
// (API_SPEC §1 writes it X-Workspace-ID; header names are case-insensitive and
// this is Go's canonical form).
const HeaderWorkspaceID = "X-Workspace-Id"

// WorkspaceAuthorizer resolves whether a user may act in a workspace and
// with which role: ErrWorkspaceNotFound if it doesn't exist,
// ErrWorkspaceForbidden if they aren't a member. *service.WorkspaceService
// satisfies it.
type WorkspaceAuthorizer interface {
	Authorize(ctx context.Context, userID, workspaceID uuid.UUID) (service.Workspace, error)
}

// WorkspaceScope is the verified workspace a request acts in, and the caller's
// role there (from their membership, ADR-041).
type WorkspaceScope struct {
	ID   uuid.UUID
	Role service.WorkspaceRole
}

type workspaceScopeKey struct{}

// WithWorkspaceScope returns ctx carrying the verified workspace scope.
func WithWorkspaceScope(ctx context.Context, scope WorkspaceScope) context.Context {
	return context.WithValue(ctx, workspaceScopeKey{}, scope)
}

var errNoWorkspaceScope = errors.New("workspace scope not found in context")

// WorkspaceScopeFromContext returns the scope RequireWorkspace verified. An
// error means the route is missing the middleware: a programming error.
func WorkspaceScopeFromContext(ctx context.Context) (WorkspaceScope, error) {
	scope, ok := ctx.Value(workspaceScopeKey{}).(WorkspaceScope)
	if !ok {
		return WorkspaceScope{}, errNoWorkspaceScope
	}
	return scope, nil
}

// RequireWorkspace is tenant-isolation layer 2 (SECURITY.md §8): it reads
// X-Workspace-ID, verifies the authenticated user is a live member of that
// workspace, and puts the verified scope (with their role) on the context. Handlers and services take the
// workspace id only from there, never from a request body. Mount it after
// RequireAuth.
//
//   - missing or malformed header → 400 bad_request
//   - no such (or deleted) workspace → 404 not_found
//   - a workspace they aren't (or are no longer) a member of → 403
//     workspace_access_denied
//   - a member, but from an address the workspace doesn't allow → 403
//     ip_not_allowed (ADR-083)
func RequireWorkspace(authz WorkspaceAuthorizer, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := UserIDFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Authentication required"))
				return
			}
			raw := r.Header.Get(HeaderWorkspaceID)
			token, isToken := ServiceTokenFromContext(r.Context())
			if isToken && raw == "" {
				// A token belongs to one workspace (ADR-065): the header
				// is optional.
				raw = token.WorkspaceID.String()
			}
			if raw == "" {
				response.Error(w, apperrors.BadRequest("The X-Workspace-ID header is required.").WithField(HeaderWorkspaceID))
				return
			}
			workspaceID, err := uuid.Parse(raw)
			if err != nil {
				response.Error(w, apperrors.BadRequest("The X-Workspace-ID header must be a workspace id.").WithField(HeaderWorkspaceID))
				return
			}

			if isToken && workspaceID != token.WorkspaceID {
				response.Error(w, apperrors.Forbidden("This token belongs to another workspace."))
				return
			}

			ws, err := authorizeCaller(r.Context(), authz, userID, workspaceID)
			if err != nil {
				appErr := httperr.FromService(err, "Failed to verify workspace access.")
				if appErr.HTTPStatus >= http.StatusInternalServerError {
					log.Error("authorize workspace", zap.Error(err), zap.String("workspace_id", workspaceID.String()), RequestIDField(w))
				}
				response.Error(w, appErr)
				return
			}

			ctx := WithWorkspaceScope(r.Context(), WorkspaceScope{ID: workspaceID, Role: ws.Role})
			// The services check permissions against this actor (ADR-042);
			// it is set only here, after the membership is verified.
			a := service.Actor{UserID: userID, WorkspaceID: workspaceID, Role: ws.Role}
			if isToken {
				a.TokenID = &token.TokenID
			}
			ctx = service.WithActor(ctx, a)
			ctx = WithRecheck(ctx, func(ctx context.Context) (bool, error) {
				now, err := authorizeCaller(ctx, authz, userID, workspaceID)
				return err == nil && now.Role == ws.Role, err
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// authorizeCaller authorizes a person or, with a service token, a service
// account, whose IP allowlist is another (ADR-083).
func authorizeCaller(ctx context.Context, authz WorkspaceAuthorizer, userID, workspaceID uuid.UUID) (service.Workspace, error) {
	if _, ok := ServiceTokenFromContext(ctx); ok {
		ctx = service.AsServiceAccount(ctx)
	}
	return authz.Authorize(ctx, userID, workspaceID)
}
