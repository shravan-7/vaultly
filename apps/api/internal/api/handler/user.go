package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// UserHandler handles user-related HTTP requests
type UserHandler struct {
	userService *service.UserService
	jwtManager  *jwt.Manager
	cfg         *config.Config
}

// NewUserHandler creates a new user handler
func NewUserHandler(userService *service.UserService, jwtManager *jwt.Manager, cfg *config.Config) *UserHandler {
	return &UserHandler{
		userService: userService,
		jwtManager:  jwtManager,
		cfg:         cfg,
	}
}

// Register handles POST /api/v1/auth/register
func (h *UserHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, err.Error())
		return
	}

	user, err := h.userService.RegisterUser(c.Request.Context(), req.Email, req.Password, req.FullName)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrUserAlreadyExists):
			response.SendError(c, http.StatusConflict, string(apperrors.ErrConflict), "A user with this email already exists.")
			return
		default:
			response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to create user.")
			return
		}
	}

	userResp := dto.UserResponse{
		ID:            uuid.UUID(user.ID.Bytes).String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerifiedAt.Valid,
		CreatedAt:     user.CreatedAt.Time.Format("2006-01-02T15:04:05Z"),
	}

	response.Success(c, http.StatusCreated, dto.RegisterResponse{
		User:    userResp,
		Message: "Registration successful. Please check your email to verify your account.",
	})
}

// Login handles POST /api/v1/auth/login
func (h *UserHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, err.Error())
		return
	}

	user, err := h.userService.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid email or password.")
			return
		}
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to authenticate user.")
		return
	}

	userID := uuid.UUID(user.ID.Bytes)

	// Create refresh token
	refreshToken, err := h.userService.CreateRefreshToken(
		c.Request.Context(),
		userID,
		h.cfg.JWTRefreshTTL,
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)
	if err != nil {
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to create refresh token.")
		return
	}

	// Generate JWT access token with refresh token ID
	accessToken, err := h.jwtManager.GenerateAccessToken(userID, &refreshToken.ID)
	if err != nil {
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to generate access token.")
		return
	}

	userResp := dto.UserResponse{
		ID:            userID.String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerifiedAt.Valid,
		CreatedAt:     user.CreatedAt.Time.Format("2006-01-02T15:04:05Z"),
	}

	// Set refresh token cookie with HttpOnly; Secure; SameSite=Strict per SECURITY.md §3.2
	// MaxAge is in seconds (7 days)
	// Secure flag enabled for all non-development environments (staging, production, etc.)
	secureCookie := h.cfg.AppEnv != "development"
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(
		"vaultly_refresh",
		refreshToken.Token,
		int(h.cfg.JWTRefreshTTL.Seconds()),
		"/",
		"",
		secureCookie,
		true, // HttpOnly
	)

	response.Success(c, http.StatusOK, dto.LoginResponse{
		AccessToken: accessToken,
		ExpiresAt:   refreshToken.ExpiresAt.Format("2006-01-02T15:04:05Z"),
		User:        userResp,
	})
}

// Refresh handles POST /api/v1/auth/refresh
// Implements token rotation: validates old token from cookie, revokes it, issues new tokens
func (h *UserHandler) Refresh(c *gin.Context) {
	// Read refresh token from HttpOnly cookie
	refreshToken, err := c.Cookie("vaultly_refresh")
	if err != nil || refreshToken == "" {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Missing refresh token cookie.")
		return
	}

	// Extract the refresh token ID from the current access token claims
	// The client should include the current access token in Authorization header
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Missing authorization header.")
		return
	}

	// Parse the access token to get the refresh token ID
	// Format: "Bearer <token>"
	var accessToken string
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		accessToken = authHeader[7:]
	} else {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid authorization header format.")
		return
	}

	claims, err := h.jwtManager.ValidateToken(accessToken)
	if err != nil {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid or expired access token.")
		return
	}

	if claims.RefreshTokenID == nil {
		response.SendError(c, http.StatusBadRequest, string(apperrors.ErrInternal), "Access token does not contain refresh token ID.")
		return
	}

	// Validate the refresh token and get new tokens
	userID, newRefreshToken, err := h.userService.RefreshAccessToken(
		c.Request.Context(),
		*claims.RefreshTokenID,
		refreshToken,
		h.cfg.JWTRefreshTTL,
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidRefreshToken):
			response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid or expired refresh token.")
			return
		case errors.Is(err, service.ErrRefreshTokenReused):
			response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Refresh token was revoked. Please login again.")
			return
		default:
			response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to refresh token.")
			return
		}
	}

	// Generate new access token
	newAccessToken, err := h.jwtManager.GenerateAccessToken(userID, &newRefreshToken.ID)
	if err != nil {
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to generate access token.")
		return
	}

	// Set new refresh token cookie with token rotation
	// Secure flag enabled for all non-development environments
	secureCookie := h.cfg.AppEnv != "development"
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(
		"vaultly_refresh",
		newRefreshToken.Token,
		int(h.cfg.JWTRefreshTTL.Seconds()),
		"/",
		"",
		secureCookie,
		true, // HttpOnly
	)

	response.Success(c, http.StatusOK, dto.RefreshTokenResponse{
		AccessToken:  newAccessToken,
		ExpiresAt:    newRefreshToken.ExpiresAt.Format("2006-01-02T15:04:05Z"),
	})
}

// GetMe handles GET /api/v1/users/me
// Returns the current authenticated user's information
func (h *UserHandler) GetMe(c *gin.Context) {
	// Get user ID from context (set by auth middleware)
	userID, err := middleware.GetUserID(c)
	if err != nil {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Could not get user from context")
		return
	}

	// Fetch user from database
	user, err := h.userService.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			response.SendError(c, http.StatusNotFound, string(apperrors.ErrNotFound), "User not found")
			return
		}
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to fetch user")
		return
	}

	userResp := dto.UserResponse{
		ID:            userID.String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerifiedAt.Valid,
		CreatedAt:     user.CreatedAt.Time.Format("2006-01-02T15:04:05Z"),
	}

	response.Success(c, http.StatusOK, userResp)
}

// Logout handles POST /api/v1/auth/logout
// Revokes the current refresh token
func (h *UserHandler) Logout(c *gin.Context) {
	// Get the current access token's claims
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Missing authorization header")
		return
	}

	var accessToken string
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		accessToken = authHeader[7:]
	} else {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid authorization header format")
		return
	}

	// Validate and extract claims
	claims, err := h.jwtManager.ValidateToken(accessToken)
	if err != nil {
		response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid or expired access token")
		return
	}

	// Revoke the refresh token if present
	if claims.RefreshTokenID != nil {
		// Attempt to revoke the refresh token. If it fails (already expired/revoked),
		// we still return success since the logout is effective from the client's perspective.
		revokeErr := h.userService.RevokeRefreshToken(c.Request.Context(), *claims.RefreshTokenID)
		if revokeErr != nil {
			// Token might already be expired/revoked - acceptable for logout.
			// The access token will expire naturally, fully terminating the session.
			_ = revokeErr
		}
	}

	// Clear refresh token cookie
	// Secure flag enabled for all non-development environments
	secureCookie := h.cfg.AppEnv != "development"
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(
		"vaultly_refresh",
		"",
		-1, // MaxAge -1 immediately deletes the cookie
		"/",
		"",
		secureCookie,
		true, // HttpOnly
	)

	response.Success(c, http.StatusOK, gin.H{
		"message": "Successfully logged out",
	})
}

// RequestPasswordReset handles POST /api/v1/auth/password-reset/request
// Initiates the password reset flow by generating a reset token.
// For security, always returns success even if email doesn't exist.
func (h *UserHandler) RequestPasswordReset(c *gin.Context) {
	var req dto.PasswordResetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, err.Error())
		return
	}

	// Get user by email (returns error if not found)
	user, err := h.userService.GetUser(c.Request.Context(), req.Email)
	if err != nil {
		// Don't reveal if email exists - return success anyway
		// This prevents account enumeration attacks
		response.Success(c, http.StatusOK, gin.H{
			"message": "If an account exists with this email, a password reset link has been sent.",
		})
		return
	}

	// Generate password reset token (1 hour TTL)
	resetTokenData, err := h.userService.CreatePasswordResetToken(c.Request.Context(), uuid.UUID(user.ID.Bytes), 1*time.Hour)
	if err != nil {
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to generate reset token.")
		return
	}

	// TODO: In production, send email with resetTokenData.Token
	// For now, return the token in response for testing
	response.Success(c, http.StatusOK, gin.H{
		"message":    "Password reset token generated (email not implemented)",
		"resetToken": resetTokenData.Token, // Remove in production - send via email
		"expiresAt":  resetTokenData.ExpiresAt.Format("2006-01-02T15:04:05Z"),
	})
}

// ResetPassword handles POST /api/v1/auth/password-reset/confirm
// Validates a reset token and updates the user's password.
func (h *UserHandler) ResetPassword(c *gin.Context) {
	var req dto.PasswordResetConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, err.Error())
		return
	}

	// The token is hex-encoded (64 hex chars), decode it first
	tokenRaw, err := hex.DecodeString(req.Token)
	if err != nil {
		response.SendError(c, http.StatusBadRequest, string(apperrors.ErrBadRequest), "Invalid token format.")
		return
	}

	// Hash the raw token bytes with SHA-256 for database lookup
	tokenHashBytes := sha256.Sum256(tokenRaw)
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	// Reset the password (also revokes all refresh tokens)
	err = h.userService.ResetPassword(c.Request.Context(), tokenHash, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidPasswordResetToken) {
			response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid or expired reset token.")
			return
		}
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to reset password.")
		return
	}

	response.Success(c, http.StatusOK, gin.H{
		"message": "Password reset successfully. Please login with your new password.",
	})
}

// RequestEmailVerification handles POST /api/v1/auth/email-verification/request
// Generates a new email verification token for the user's email.
func (h *UserHandler) RequestEmailVerification(c *gin.Context) {
	var req dto.EmailVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, err.Error())
		return
	}

	// Generate email verification token (24 hour TTL)
	verifyToken, err := h.userService.RequestEmailVerification(c.Request.Context(), req.Email, 24*time.Hour)
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			response.SendError(c, http.StatusNotFound, string(apperrors.ErrNotFound), "No account found with this email.")
			return
		}
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to generate verification token.")
		return
	}

	// TODO: In production, send email with verifyToken.Token
	// For now, return the token in response for testing
	response.Success(c, http.StatusOK, gin.H{
		"message":     "Email verification token generated (email not implemented)",
		"verifyToken": verifyToken.Token, // Remove in production - send via email
		"expiresAt":   verifyToken.ExpiresAt.Format("2006-01-02T15:04:05Z"),
	})
}

// VerifyEmail handles POST /api/v1/auth/verify-email
// Validates an email verification token and marks the user's email as verified.
func (h *UserHandler) VerifyEmail(c *gin.Context) {
	var req dto.VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, err.Error())
		return
	}

	// The token is hex-encoded (64 hex chars), decode it first
	tokenRaw, err := hex.DecodeString(req.Token)
	if err != nil {
		response.SendError(c, http.StatusBadRequest, string(apperrors.ErrBadRequest), "Invalid token format.")
		return
	}

	// Hash the raw token bytes with SHA-256 for database lookup
	tokenHashBytes := sha256.Sum256(tokenRaw)
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	// Verify the email
	user, err := h.userService.VerifyEmail(c.Request.Context(), tokenHash)
	if err != nil {
		if errors.Is(err, service.ErrInvalidEmailVerificationToken) {
			response.SendError(c, http.StatusUnauthorized, string(apperrors.ErrInvalidAuth), "Invalid or expired verification token.")
			return
		}
		response.SendError(c, http.StatusInternalServerError, string(apperrors.ErrInternal), "Failed to verify email.")
		return
	}

	userResp := dto.UserResponse{
		ID:            uuid.UUID(user.ID.Bytes).String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerifiedAt.Valid,
		CreatedAt:     user.CreatedAt.Time.Format("2006-01-02T15:04:05Z"),
	}

	response.Success(c, http.StatusOK, gin.H{
		"message": "Email verified successfully.",
		"user":    userResp,
	})
}
