package middleware

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

const (
	// UserIDKey is the context key where the user ID is stored
	UserIDKey ctxKey = "user_id"
)

type ctxKey string

// Sentinel errors for GetUserID. These are programming errors — the auth
// middleware must run first to inject the user ID — so they are package-level
// sentinels (comparable via errors.Is) rather than ad-hoc errors.New calls.
var (
	errUserIDNotInContext = errors.New("user ID not found in context")
	errInvalidUserIDType  = errors.New("invalid user ID type in context")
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

// AuthMiddleware validates JWT tokens and injects user ID into context
type AuthMiddleware struct {
	validator TokenValidator
}

// NewAuthMiddleware creates a new auth middleware
func NewAuthMiddleware(validator TokenValidator) *AuthMiddleware {
	return &AuthMiddleware{
		validator: validator,
	}
}

// RequireAuth validates the JWT token and sets the user ID in the context
func (m *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract the bearer token via the shared parser (also used by the
		// Logout handler) so the two can't drift apart on header-shape rules.
		tokenString, err := ParseBearerToken(c.GetHeader("Authorization"))
		if err != nil {
			response.Error(c, apperrors.Unauthorized("Missing or invalid authorization header"))
			c.Abort()
			return
		}

		// Validate token
		claims, err := m.validator.ValidateToken(tokenString)
		if err != nil {
			response.Error(c, apperrors.Unauthorized("Invalid or expired token"))
			c.Abort()
			return
		}

		// The subject carries the user's UUID; parse it before stashing in
		// context. A valid token always has a UUID subject, so a parse failure
		// means the token is malformed.
		userID, err := claims.UserID()
		if err != nil {
			response.Error(c, apperrors.Unauthorized("Invalid token subject"))
			c.Abort()
			return
		}

		// Set user ID in context
		c.Set(string(UserIDKey), userID)

		c.Next()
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

// GetUserID extracts the user ID from the Gin context
func GetUserID(c *gin.Context) (uuid.UUID, error) {
	userID, exists := c.Get(string(UserIDKey))
	if !exists {
		return uuid.Nil, errUserIDNotInContext
	}

	uid, ok := userID.(uuid.UUID)
	if !ok {
		return uuid.Nil, errInvalidUserIDType
	}

	return uid, nil
}

// MustGetUserID extracts the user ID or panics
// Use this only when you're sure the middleware has run
func MustGetUserID(c *gin.Context) uuid.UUID {
	userID, err := GetUserID(c)
	if err != nil {
		panic(err)
	}
	return userID
}
