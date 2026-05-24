package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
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

	response.Success(c, http.StatusOK, dto.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken.Token,
		ExpiresAt:    refreshToken.ExpiresAt.Format("2006-01-02T15:04:05Z"),
		User:         userResp,
	})
}
