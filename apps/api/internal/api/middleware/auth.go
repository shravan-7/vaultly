package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/service"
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

// RevocationChecker reports whose a signature-valid access token is, and
// whether it has been revoked: individually by jti (logout), or by the user's cutoff because it was
// issued at or before a password change (ADR-024). The concrete
// *service.AccessTokenService satisfies it; tests supply a stub.
type RevocationChecker interface {
	Check(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time, refreshTokenID *uuid.UUID) (service.TokenCheck, error)
}

// ServiceTokenChecker authenticates a service account's bearer token
// (Slice 8.1, ADR-065). *service.ServiceTokenAuthenticator satisfies it.
type ServiceTokenChecker interface {
	Authenticate(ctx context.Context, bearer string) (service.ServiceTokenIdentity, error)
}

// AuthMiddleware validates JWT tokens, rejects revoked ones, and injects user
// ID into the request context.
type AuthMiddleware struct {
	validator     TokenValidator
	revocations   RevocationChecker
	serviceTokens ServiceTokenChecker
}

// WithServiceTokens lets RequireAuthOrServiceToken accept service tokens.
// Without it, that middleware takes JWTs only.
func (m *AuthMiddleware) WithServiceTokens(c ServiceTokenChecker) *AuthMiddleware {
	m.serviceTokens = c
	return m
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
// the next handler. It is plain net/http middleware (ADR-023).
func (m *AuthMiddleware) RequireAuth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if authed, ok := m.authenticateJWT(w, r); ok {
				next.ServeHTTP(w, authed)
			}
		})
	}
}

// RequireAuthOrServiceToken is RequireAuth that also takes a service
// account's token (ADR-065). Only the routes a token may use are mounted
// behind it; everywhere else RequireAuth refuses a token as an invalid JWT.
// A token puts its account's id on the context as the user, and the token
// on the context for RequireWorkspace, the rate limit and the audit log.
// failures (nil for none) spends each refused token from the client's IP
// budget, and refuses an IP over it before any lookup.
func (m *AuthMiddleware) RequireAuthOrServiceToken(failures *FailureBudget) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bearer, err := ParseBearerToken(r.Header.Get("Authorization"))
			if err != nil || m.serviceTokens == nil || !service.LooksLikeServiceToken(bearer) {
				if authed, ok := m.authenticateJWT(w, r); ok {
					next.ServeHTTP(w, authed)
				}
				return
			}
			if failures.refuseIfBlocked(w, r) {
				return
			}
			id, err := m.serviceTokens.Authenticate(r.Context(), bearer)
			switch {
			case errors.Is(err, service.ErrInvalidServiceToken):
				if !failures.fail(w, r) {
					response.Error(w, apperrors.Unauthorized("Invalid, expired or revoked token"))
				}
				return
			case err != nil:
				response.Error(w, apperrors.Internal(err, "Failed to verify the token."))
				return
			}
			ctx := WithUserID(r.Context(), id.ServiceAccountID)
			ctx = WithServiceToken(ctx, id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// authenticateJWT checks the request's bearer JWT and returns the request
// carrying its user. On failure it has written the 401 (or 500).
func (m *AuthMiddleware) authenticateJWT(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	// Extract the bearer token via the shared parser (also used by the
	// Logout handler) so the two can't drift apart on header-shape rules.
	tokenString, err := ParseBearerToken(r.Header.Get("Authorization"))
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Missing or invalid authorization header"))
		return r, false
	}

	claims, err := m.validator.ValidateToken(tokenString)
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Invalid or expired token"))
		return r, false
	}

	// The subject carries the user's UUID; parse it before stashing in
	// context. A valid token always has a UUID subject, so a parse failure
	// means the token is malformed.
	userID, err := claims.UserID()
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Invalid token subject"))
		return r, false
	}

	// Revocation (ADR-024, #45). A token without a UUID jti and an iat
	// could never be revoked, so it is refused. This also covers tokens
	// minted before jti existed; the client's 401 → refresh path re-issues
	// them.
	jti, err := claims.TokenID()
	if err != nil || claims.IssuedAt == nil {
		response.Error(w, apperrors.Unauthorized("Invalid or expired token"))
		return r, false
	}
	check, err := m.revocations.Check(r.Context(), jti, userID, claims.IssuedAt.Time, claims.RefreshTokenID)
	if err != nil {
		// Fail closed, but with 500 rather than 401: the token is not
		// known to be bad, and a 401 would push the client into a
		// refresh/logout cycle over a transient store outage.
		response.Error(w, apperrors.Internal(err, "Failed to verify access token."))
		return r, false
	}
	if check.Revoked {
		response.Error(w, apperrors.Unauthorized("Token has been revoked"))
		return r, false
	}

	ctx := withUser(WithUserID(r.Context(), userID), &check.User)
	if claims.ExpiresAt != nil {
		ctx = WithTokenExpiry(ctx, claims.ExpiresAt.Time)
	}
	ctx = WithRecheck(ctx, func(ctx context.Context) (bool, error) {
		now, err := m.revocations.Check(ctx, jti, userID, claims.IssuedAt.Time, claims.RefreshTokenID)
		return !now.Revoked, err
	})
	if claims.RefreshTokenID != nil {
		// The session, for re-verification (ADR-051).
		ctx = WithRefreshTokenID(ctx, *claims.RefreshTokenID)
	}
	return r.WithContext(ctx), true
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
