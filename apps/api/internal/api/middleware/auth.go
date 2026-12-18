package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// TokenValidator is the read half of the JWT seam: validate an access token and
// return its claims. It lives here at its narrowest consumer — the middleware
// never issues tokens — so it depends only on what it uses (Interface
// Segregation). handler.TokenManager embeds this type for callers that also
// issue. The concrete *jwt.Manager satisfies it in production; tests supply a
// stub.
type TokenValidator interface {
	ValidateToken(tokenString string) (*jwt.Claims, error)
}

// RevocationChecker reports whether a signature-valid access token has been
// revoked: individually by jti (logout), or by the user's cutoff because it was
// issued at or before a password change (ADR-024). The concrete
// *service.AccessTokenService satisfies it; tests supply a stub.
type RevocationChecker interface {
	IsRevoked(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time, refreshTokenID *uuid.UUID) (bool, error)
}

// AuthMiddleware validates JWT tokens, rejects revoked ones, and injects user
// ID into the request context.
type AuthMiddleware struct {
	validator   TokenValidator
	revocations RevocationChecker
}

// NewAuthMiddleware creates a new auth middleware. Every signature-valid token
// is also checked against revocations before the request proceeds.
func NewAuthMiddleware(validator TokenValidator, revocations RevocationChecker) *AuthMiddleware {
	return &AuthMiddleware{
		validator:   validator,
		revocations: revocations,
	}
}

// RequireAuth validates the JWT bearer token and, on success, injects the user
// ID into the request context via WithUserID so downstream handlers read it with
// UserIDFromContext. On any failure it writes a 401 envelope and does not call
// the next handler. It is plain net/http middleware (ADR-023), replacing the
// previous gin.HandlerFunc.
func (m *AuthMiddleware) RequireAuth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Extract the bearer token via the shared parser (also used by the
			// Logout handler) so the two can't drift apart on header-shape rules.
			tokenString, err := ParseBearerToken(r.Header.Get("Authorization"))
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Missing or invalid authorization header"))
				return
			}

			claims, err := m.validator.ValidateToken(tokenString)
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Invalid or expired token"))
				return
			}

			// The subject carries the user's UUID; parse it before stashing in
			// context. A valid token always has a UUID subject, so a parse failure
			// means the token is malformed.
			userID, err := claims.UserID()
			if err != nil {
				response.Error(w, apperrors.Unauthorized("Invalid token subject"))
				return
			}

			// Revocation (ADR-024, #45). A token without a UUID jti and an iat
			// could never be revoked, so it is refused. This also covers tokens
			// minted before jti existed; the client's 401 → refresh path re-issues
			// them.
			jti, err := claims.TokenID()
			if err != nil || claims.IssuedAt == nil {
				response.Error(w, apperrors.Unauthorized("Invalid or expired token"))
				return
			}
			revoked, err := m.revocations.IsRevoked(r.Context(), jti, userID, claims.IssuedAt.Time, claims.RefreshTokenID)
			if err != nil {
				// Fail closed, but with 500 rather than 401: the token is not
				// known to be bad, and a 401 would push the client into a
				// refresh/logout cycle over a transient store outage.
				response.Error(w, apperrors.Internal(err, "Failed to verify access token."))
				return
			}
			if revoked {
				response.Error(w, apperrors.Unauthorized("Token has been revoked"))
				return
			}

			ctx := WithUserID(r.Context(), userID)
			if claims.RefreshTokenID != nil {
				// The session, for re-verification (ADR-051).
				ctx = WithRefreshTokenID(ctx, *claims.RefreshTokenID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ErrMalformedAuthHeader is returned by ParseBearerToken when the Authorization
// header is absent or not a single "Bearer <token>" value. It is a comparable
// sentinel so callers can match it via errors.Is, though most just translate it
// to a 401 in their preferred error code.
var ErrMalformedAuthHeader = errors.New("authorization header must be 'Bearer <token>'")

// ParseBearerToken extracts the opaque token from a "Bearer <token>"
// Authorization header. It is the single place that parsing lives, so the auth
// middleware and the Logout handler cannot drift apart on header-shape rules —
// they previously each hand-rolled it (Split vs. prefix-slice) with subtly
// different behavior. It demands exactly two space-separated parts whose scheme
// is exactly "Bearer" (case-sensitive, matching the prior middleware — RFC 6750
// §2.1 permits case-insensitive schemes, but we keep it strict for simplicity);
// an empty or otherwise-shaped header yields ErrMalformedAuthHeader for the
// caller to map to its error code.
func ParseBearerToken(authHeader string) (string, error) {
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return "", ErrMalformedAuthHeader
	}
	return parts[1], nil
}
