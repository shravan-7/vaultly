package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

const messageKey = "message"

// formatTime renders a timestamp in the API's wire format: RFC 3339 in UTC. The
// previous "2006-01-02T15:04:05Z" literal hard-coded a "Z" (UTC) suffix, which
// mislabelled any non-UTC time as UTC; converting to UTC first keeps the
// trailing-"Z" shape clients expect while making the value truthful.
func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// TokenIssuer is the write half of the JWT seam: mint an access token for a
// user, optionally binding the refresh-token id used for rotation. The handler
// is the only issuer consumer; the middleware never issues.
type TokenIssuer interface {
	GenerateAccessToken(userID uuid.UUID, refreshTokenID *uuid.UUID) (string, error)
}

// TokenManager composes TokenIssuer with middleware.TokenValidator for callers
// that both issue and validate access tokens (the auth handler: Login/Refresh
// issue, Logout validates). The concrete *jwt.Manager satisfies it; tests
// supply a stub.
type TokenManager interface {
	TokenIssuer
	middleware.TokenValidator
}

// UserService is the consumer-owned port for the auth handler's user-service
// dependency: the subset of *service.UserService methods the handler calls. It
// inverts the dependency — the handler owns the contract it needs, and the
// concrete *service.UserService satisfies it structurally at the call site (no
// adapter glue), mirroring the consumer-side TokenIssuer/TokenValidator ports
// (ADR-014). Methods return the domain service.User (ADR-021).
type UserService interface {
	RegisterUser(ctx context.Context, email, password, fullName string) (service.User, error)
	Login(ctx context.Context, email, password string) (service.User, error)
	GetUserByID(ctx context.Context, userID uuid.UUID) (service.User, error)
	RequestPasswordReset(ctx context.Context, email string, ttl time.Duration) (*service.PasswordResetTokenData, error)
	ResetPassword(ctx context.Context, plainToken, newPassword string) error
	RequestEmailVerification(ctx context.Context, email string, ttl time.Duration) (*service.EmailVerificationTokenData, error)
	VerifyEmail(ctx context.Context, plainToken string) (service.User, error)
}

// RefreshService is the consumer-owned port for the auth handler's refresh-
// token dependency: Issue / Rotate / Revoke. Same consumer-side pattern as
// UserService (ADR-014); the concrete *service.RefreshTokenService satisfies it
// structurally at the call site.
type RefreshService interface {
	Issue(ctx context.Context, userID uuid.UUID, ttl time.Duration, ipAddress, userAgent string) (*service.RefreshTokenData, error)
	Rotate(ctx context.Context, plainToken string, ttl time.Duration, ipAddress, userAgent string) (uuid.UUID, *service.RefreshTokenData, error)
	Revoke(ctx context.Context, tokenID uuid.UUID) error
}

// AccessTokenRevoker is the consumer-owned port Logout uses to revoke the
// presented access token by jti (ADR-024). The concrete
// *service.AccessTokenService satisfies it structurally.
type AccessTokenRevoker interface {
	Revoke(ctx context.Context, jti, userID uuid.UUID, expiresAt time.Time) error
}

// SessionRevoker is the consumer-owned port LogoutAll uses to end every
// session a user has (ADR-025). The concrete *service.SessionRevoker
// satisfies it structurally.
type SessionRevoker interface {
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
}

// UserHandler handles user-related HTTP requests
type UserHandler struct {
	userService    UserService
	refreshService RefreshService
	accessTokens   AccessTokenRevoker
	sessions       SessionRevoker
	tokenManager   TokenManager
	refreshCookie  *cookie.RefreshCookie
	cfg            *config.Config
	log            *zap.Logger
}

// NewUserHandler creates a new user handler. log receives debug-level token
// telemetry (reset / verification tokens issued out-of-band) in development
// only, until the mailer is wired — see logIssuedTokenInDev.
func NewUserHandler(userService UserService, refreshService RefreshService, accessTokens AccessTokenRevoker, sessions SessionRevoker, tokenManager TokenManager, cfg *config.Config, log *zap.Logger) *UserHandler {
	return &UserHandler{
		userService:    userService,
		refreshService: refreshService,
		accessTokens:   accessTokens,
		sessions:       sessions,
		tokenManager:   tokenManager,
		refreshCookie:  cookie.NewRefreshCookie(cfg.AppEnv),
		cfg:            cfg,
		log:            log,
	}
}

// Register handles POST /api/v1/auth/register
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if !bindJSON(w, r, &req) {
		return
	}

	user, err := h.userService.RegisterUser(r.Context(), req.Email, req.Password, req.FullName)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to create user."))
		return
	}

	userResp := dto.UserResponse{
		ID:            user.ID.String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerified,
		CreatedAt:     formatTime(user.CreatedAt),
	}

	response.Success(w, http.StatusCreated, dto.RegisterResponse{
		User:    userResp,
		Message: "Registration successful. Please check your email to verify your account.",
	})
}

// Login handles POST /api/v1/auth/login
func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if !bindJSON(w, r, &req) {
		return
	}

	user, err := h.userService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to authenticate user."))
		return
	}

	userID := user.ID

	// Create refresh token. The client IP comes from the realip middleware
	// (replacing gin's c.ClientIP()) and the user agent from the request header.
	refreshToken, err := h.refreshService.Issue(
		r.Context(),
		userID,
		h.cfg.JWTRefreshTTL,
		middleware.ClientIPFromContext(r.Context()),
		r.Header.Get("User-Agent"),
	)
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Failed to create refresh token."))
		return
	}

	// Generate JWT access token with refresh token ID
	accessToken, err := h.tokenManager.GenerateAccessToken(userID, &refreshToken.ID)
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Failed to generate access token."))
		return
	}

	userResp := dto.UserResponse{
		ID:            userID.String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerified,
		CreatedAt:     formatTime(user.CreatedAt),
	}

	// Set the refresh-token cookie — HttpOnly; Secure; SameSite=Strict per
	// SECURITY.md §3.2 — through the owning cookie module.
	h.refreshCookie.Set(w, refreshToken.Token, h.cfg.JWTRefreshTTL)

	response.Success(w, http.StatusOK, dto.LoginResponse{
		AccessToken: accessToken,
		ExpiresAt:   formatTime(refreshToken.ExpiresAt),
		User:        userResp,
	})
}

// Refresh handles POST /api/v1/auth/refresh
// Implements token rotation: validates old token from cookie, revokes it, issues new tokens
func (h *UserHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	// Read the refresh token from the HttpOnly cookie.
	refreshToken := h.refreshCookie.Get(r)
	if refreshToken == "" {
		response.Error(w, apperrors.InvalidAuth("Missing refresh token cookie."))
		return
	}

	userID, newRefreshToken, err := h.refreshService.Rotate(
		r.Context(),
		refreshToken,
		h.cfg.JWTRefreshTTL,
		middleware.ClientIPFromContext(r.Context()),
		r.Header.Get("User-Agent"),
	)
	if err != nil {
		// A rejected token (unknown, expired, or reused) is dead, so clear the
		// cookie. Left in place, it strands the user: the web edge proxy treats
		// "refresh cookie present" as "signed in" and bounces /signin back to
		// /dashboard, so the client's terminal logout never reaches the sign-in
		// page (#56). An infrastructure error leaves the cookie alone; the token
		// may still be valid. So does a superseded token (ADR-037): the request
		// that won the race may already have set the new cookie, and clearing
		// here would delete it.
		if errors.Is(err, service.ErrInvalidRefreshToken) || errors.Is(err, service.ErrRefreshTokenReused) {
			h.refreshCookie.Clear(w)
		}
		response.Error(w, httperr.FromService(err, "Failed to refresh token."))
		return
	}

	// Generate new access token
	newAccessToken, err := h.tokenManager.GenerateAccessToken(userID, &newRefreshToken.ID)
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Failed to generate access token."))
		return
	}

	// Rotate the refresh-token cookie with the newly issued token.
	h.refreshCookie.Set(w, newRefreshToken.Token, h.cfg.JWTRefreshTTL)

	response.Success(w, http.StatusOK, dto.RefreshTokenResponse{
		AccessToken: newAccessToken,
		ExpiresAt:   formatTime(newRefreshToken.ExpiresAt),
	})
}

// GetMe handles GET /api/v1/users/me
// Returns the current authenticated user's information
func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	// Get user ID from context (set by auth middleware)
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.InvalidAuth("Could not get user from context"))
		return
	}

	// Fetch user from database
	user, err := h.userService.GetUserByID(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to fetch user"))
		return
	}

	userResp := dto.UserResponse{
		ID:            userID.String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerified,
		CreatedAt:     formatTime(user.CreatedAt),
	}

	response.Success(w, http.StatusOK, userResp)
}

// Logout handles POST /api/v1/auth/logout
// Revokes the current refresh token and the presented access token, then
// clears the refresh cookie.
func (h *UserHandler) Logout(w http.ResponseWriter, r *http.Request) {
	// Extract the bearer token via the shared parser used by the auth middleware.
	accessToken, err := middleware.ParseBearerToken(r.Header.Get("Authorization"))
	if err != nil {
		response.Error(w, apperrors.InvalidAuth("Missing or invalid authorization header"))
		return
	}

	// Validate and extract claims
	claims, err := h.tokenManager.ValidateToken(accessToken)
	if err != nil {
		response.Error(w, apperrors.InvalidAuth("Invalid or expired access token"))
		return
	}

	// Revoke the refresh token if present
	if claims.RefreshTokenID != nil {
		// Attempt to revoke the refresh token. If it fails (already expired/revoked),
		// we still return success since the logout is effective from the client's perspective.
		revokeErr := h.refreshService.Revoke(r.Context(), *claims.RefreshTokenID)
		if revokeErr != nil {
			// A failed revoke is acceptable for logout — the token may already be
			// expired/revoked — but surface it at warn so a persistent failure
			// (store down, not a benign already-revoked token) is observable
			// instead of silently dropped.
			h.log.Warn("logout: failed to revoke refresh token",
				zap.String("refresh_token_id", claims.RefreshTokenID.String()),
				zap.Error(revokeErr),
			)
		}
	}

	// Clear the refresh-token cookie. Done before the access-token revoke so
	// the browser drops the session even if that revoke fails below.
	h.refreshCookie.Clear(w)

	// Revoke the presented access token so it stops working now, not at its
	// exp (ADR-024, #45). A token with no jti predates revocation and is
	// already refused by the auth middleware, so there is nothing to revoke.
	// Unlike the refresh revoke above, a failure here is reported: answering
	// "logged out" while the access token is still live would be a false
	// security guarantee.
	if jti, jtiErr := claims.TokenID(); jtiErr == nil && claims.ExpiresAt != nil {
		userID, uidErr := claims.UserID()
		if uidErr != nil {
			response.Error(w, apperrors.InvalidAuth("Invalid or expired access token"))
			return
		}
		if err := h.accessTokens.Revoke(r.Context(), jti, userID, claims.ExpiresAt.Time); err != nil {
			response.Error(w, apperrors.Internal(err, "Failed to revoke access token."))
			return
		}
	}

	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "Successfully logged out",
	})
}

// LogoutAll handles POST /api/v1/auth/logout-all ("sign out everywhere").
// It runs behind the auth middleware, so the caller is identified by a valid,
// non-revoked access token. It ends every session the user has (all refresh
// tokens, and every access token issued so far, including this one) and
// clears this browser's refresh cookie (ADR-025).
func (h *UserHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Could not get user from context"))
		return
	}

	if err := h.sessions.RevokeAllForUser(r.Context(), userID); err != nil {
		// Nothing was revoked (one transaction), so don't claim otherwise. The
		// cookie stays too: the session is still valid.
		response.Error(w, apperrors.Internal(err, "Failed to sign out of all sessions."))
		return
	}

	h.refreshCookie.Clear(w)
	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "Signed out of all sessions.",
	})
}

// logIssuedTokenInDev is the only place a plaintext reset / verification token
// may leave the process, and it does so in development only (#23). Until the
// mailer is wired there is no out-of-band delivery, so local dev and the
// integration suite recover the token from this debug line.
//
// The APP_ENV check is the real gate; the debug level is not. The log level can
// be flipped to debug at runtime via SIGHUP (cmd/api setupLogLevelToggle), so a
// level-only gate would let an operator troubleshooting staging or production
// ship every live account-takeover token to the log aggregator. Outside
// development the token is never logged at any level.
func (h *UserHandler) logIssuedTokenInDev(message, token string, expiresAt time.Time) {
	if h.cfg.AppEnv != config.AppEnvDevelopment {
		return
	}
	h.log.Debug(message,
		zap.String("token", token),
		zap.String("expires_at", expiresAt.Format(time.RFC3339)),
	)
}

// RequestPasswordReset handles POST /api/v1/auth/password-reset/request
// Initiates the password reset flow by generating a reset token.
// For security, always returns success even if email doesn't exist.
func (h *UserHandler) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req dto.PasswordResetRequest
	if !bindJSON(w, r, &req) {
		return
	}

	// Delegate the lookup + token creation to the service (mirroring
	// RequestEmailVerification). The service returns (nil, nil) for an unknown
	// email, so the response body is identical whether or not the account exists
	// — it cannot be used to enumerate addresses. A genuine failure (e.g. the
	// store is unreachable) propagates as an error instead of masquerading as a
	// successful "link sent".
	resetTokenData, err := h.userService.RequestPasswordReset(r.Context(), req.Email, 1*time.Hour)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to generate reset token."))
		return
	}

	if resetTokenData != nil {
		// The reset token is delivered out-of-band (email) once the mailer is
		// wired. It must never appear in the response body — returning it would
		// let anyone who can trigger this request take over the account.
		h.logIssuedTokenInDev("password reset token issued", resetTokenData.Token, resetTokenData.ExpiresAt)
	}

	// This is also the response for an unknown email: resetTokenData is nil then
	// (the service returns (nil, nil) for it), so the body is identical whether or
	// not the account exists — it cannot be used for enumeration.
	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "If an account exists with this email, a password reset link has been sent.",
	})
}

// ResetPassword handles POST /api/v1/auth/password-reset/confirm
// Validates a reset token and updates the user's password.
func (h *UserHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req dto.PasswordResetConfirmRequest
	if !bindJSON(w, r, &req) {
		return
	}

	// Reset the password (also revokes all refresh tokens). The service hashes
	// the opaque token; a malformed/expired/used token is uniformly a 401.
	if err := h.userService.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to reset password."))
		return
	}

	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "Password reset successfully. Please login with your new password.",
	})
}

// RequestEmailVerification handles POST /api/v1/auth/email-verification/request
// Generates a new email verification token for the user's email.
// Enumeration-safe (#44), mirroring RequestPasswordReset: the response is
// identical whether or not the email belongs to an account.
func (h *UserHandler) RequestEmailVerification(w http.ResponseWriter, r *http.Request) {
	var req dto.EmailVerificationRequest
	if !bindJSON(w, r, &req) {
		return
	}

	// Generate email verification token (24 hour TTL). The service returns
	// (nil, nil) for an unknown email; only a genuine failure (e.g. the store is
	// unreachable) is an error.
	verifyToken, err := h.userService.RequestEmailVerification(r.Context(), req.Email, 24*time.Hour)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to generate verification token."))
		return
	}

	if verifyToken != nil {
		// The verification token is delivered out-of-band (email) once the mailer
		// is wired; it must never appear in the response body.
		h.logIssuedTokenInDev("email verification token issued", verifyToken.Token, verifyToken.ExpiresAt)
	}

	// Also the response for an unknown email, so it cannot be used to enumerate
	// accounts.
	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "If an account exists with this email, a verification link has been sent.",
	})
}

// VerifyEmail handles POST /api/v1/auth/verify-email
// Validates an email verification token and marks the user's email as verified.
func (h *UserHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req dto.VerifyEmailRequest
	if !bindJSON(w, r, &req) {
		return
	}

	// Verify the email. The service hashes the opaque token; a malformed/
	// expired/used token is uniformly a 401.
	user, err := h.userService.VerifyEmail(r.Context(), req.Token)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to verify email."))
		return
	}

	userResp := dto.UserResponse{
		ID:            user.ID.String(),
		Email:         user.Email,
		FullName:      user.FullName,
		EmailVerified: user.EmailVerified,
		CreatedAt:     formatTime(user.CreatedAt),
	}

	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "Email verified successfully.",
		"user":     userResp,
	})
}
