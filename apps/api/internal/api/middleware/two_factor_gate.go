package middleware

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// Two-factor authentication is mandatory for owners and admins (Slice 4.5,
// ADR-052): they hold the keys to a workspace. One without a second factor
// gets 403 two_factor_required on that workspace's routes until they turn
// one on; their account and two-factor settings stay open. Members and
// viewers aren't affected.

func twoFactorRequired() *apperrors.AppError {
	return apperrors.New(apperrors.ErrTwoFactorRequired,
		"As an owner or admin of this workspace, you must turn on two-factor authentication to continue.",
		http.StatusForbidden)
}

// checkManagerTwoFactor writes the 403 (or a 500) and returns false if a
// caller with role must have a second factor and hasn't.
func checkManagerTwoFactor(w http.ResponseWriter, r *http.Request, users UserLookup, log *zap.Logger, userID uuid.UUID, role service.WorkspaceRole) bool {
	if !role.ManagesWorkspace() {
		return true
	}
	u, err := currentUser(r.Context(), users, userID)
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		response.Error(w, apperrors.Unauthorized("Authentication required."))
		return false
	case err != nil:
		log.Error("two-factor requirement check", zap.Error(err), RequestIDField(w))
		response.Error(w, apperrors.Internal(err, "Something went wrong."))
		return false
	case !u.TwoFactorEnabled():
		response.Error(w, twoFactorRequired())
		return false
	}
	return true
}

// RequireManagerTwoFactor gates the workspace-scoped routes. It runs after
// RequireWorkspace, which puts the caller's role on the context.
func RequireManagerTwoFactor(users UserLookup, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope, err := WorkspaceScopeFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Internal(err, "Something went wrong."))
				return
			}
			userID, err := UserIDFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Authentication required."))
				return
			}
			if checkManagerTwoFactor(w, r, users, log, userID, scope.Role) {
				next.ServeHTTP(w, r)
			}
		})
	}
}

// RequireManagerTwoFactorForPath gates the /workspaces/{id} routes, which
// take the workspace from the path. A caller who isn't a member (or a bad
// id) is passed through: the handler answers that as it always has. Any
// other failure is a 500, so the gate is never skipped.
func RequireManagerTwoFactorForPath(authz WorkspaceAuthorizer, users UserLookup, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := UserIDFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Authentication required."))
				return
			}
			workspaceID, err := uuid.Parse(chi.URLParam(r, "id"))
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			ws, err := authz.Authorize(r.Context(), userID, workspaceID)
			switch {
			case errors.Is(err, service.ErrWorkspaceNotFound), errors.Is(err, service.ErrWorkspaceForbidden):
				// Not theirs to manage: the handler answers as it always has.
				next.ServeHTTP(w, r)
				return
			case errors.As(err, new(*service.IPNotAllowedError)):
				response.Error(w, httperr.FromService(err, ""))
				return
			case err != nil:
				// Fail closed: a failed check must not skip the gate.
				log.Error("two-factor requirement check", zap.Error(err), RequestIDField(w))
				response.Error(w, apperrors.Internal(err, "Something went wrong."))
				return
			}
			if checkManagerTwoFactor(w, r, users, log, userID, ws.Role) {
				next.ServeHTTP(w, r)
			}
		})
	}
}

// RequireOwnerTwoFactor asks for a second factor whatever the caller's role:
// for restoring a deleted workspace, which only its owner can do, and which
// the gates above can't look up.
func RequireOwnerTwoFactor(users UserLookup, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := UserIDFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Authentication required."))
				return
			}
			if checkManagerTwoFactor(w, r, users, log, userID, service.RoleOwner) {
				next.ServeHTTP(w, r)
			}
		})
	}
}
