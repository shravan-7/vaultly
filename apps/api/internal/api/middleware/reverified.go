package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// ReverifyChecker reports whether a session re-verified recently.
// *service.ReverifyService satisfies it.
type ReverifyChecker interface {
	Recent(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) (bool, error)
}

// RequireRecentVerification lets a request through only if its session
// re-verified (POST /auth/reverify) within the window; otherwise 403
// reverification_required, and the client asks for the password or a code
// and retries (Slice 4.4, ADR-051). It runs after RequireAuth.
func RequireRecentVerification(checker ReverifyChecker, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := UserIDFromContext(r.Context())
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Authentication required."))
				return
			}
			recent, err := checker.Recent(r.Context(), userID, RefreshTokenIDFromContext(r.Context()))
			if err != nil {
				log.Error("re-verification check", zap.Error(err), RequestIDField(w))
				response.Error(w, apperrors.Internal(err, "Something went wrong."))
				return
			}
			if !recent {
				response.Error(w, apperrors.New(apperrors.ErrReverificationRequired,
					"Confirm it's you to continue.", http.StatusForbidden))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
