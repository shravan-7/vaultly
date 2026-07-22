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
		// Get Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			response.Error(c, apperrors.Unauthorized("Missing authorization header"))
			c.Abort()
			return
		}

		// Check Bearer format
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			response.Error(c, apperrors.Unauthorized("Invalid authorization header format"))
			c.Abort()
			return
		}

		tokenString := parts[1]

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
