package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// UserLookup reads a user by id. service.UserStore satisfies it.
type UserLookup interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (service.User, error)
}

// RequireVerifiedEmail lets only users with a verified email through
// (Slice 4.1, ADR-048): everyone else gets 403 email_not_verified. It runs
// after RequireAuth on the routes that act in or on workspaces. The check is
// one primary-key read per request, so verifying takes effect at once,
// without a new token.
func RequireVerifiedEmail(users UserLookup, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := UserIDFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Authentication required."))
				return
			}
			u, err := users.GetUserByID(r.Context(), userID)
			switch {
			case errors.Is(err, service.ErrUserNotFound):
				response.Error(w, apperrors.Unauthorized("Authentication required."))
				return
			case err != nil:
				log.Error("verified email check", zap.Error(err), RequestIDField(w))
				response.Error(w, apperrors.Internal(err, "Something went wrong."))
				return
			case !u.EmailVerified:
				response.Error(w, apperrors.New(apperrors.ErrEmailNotVerified,
					"Verify your email address to continue.", http.StatusForbidden))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
