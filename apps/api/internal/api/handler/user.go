package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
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
	RequestPasswordReset(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, plainToken, newPassword string) error
	RequestEmailVerification(ctx context.Context, email string) error
	ResendEmailVerification(ctx context.Context, userID uuid.UUID) error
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
	// twoFactor starts the second sign-in step (Slice 4.2); nil: none.
	twoFactor TwoFactorChallenger
	// signIns notices browsers the account hasn't used (Slice 7.3); nil:
	// none.
	signIns      SignInNoter
	deviceCookie *cookie.DeviceCookie
}

// SignInNoter records a sign-in from a browser and returns the device
// token it should hold. *service.SessionListService satisfies it.
type SignInNoter interface {
	NoteSignIn(ctx context.Context, user *service.User, deviceToken, ip, userAgent string) string
}

// WithSignInNotices makes every new session note its browser, and email
// the owner about one the account hasn't used before (Slice 7.3).
func (h *UserHandler) WithSignInNotices(n SignInNoter) *UserHandler {
	h.signIns = n
	return h
}

// TwoFactorChallenger starts a two-factor sign-in challenge.
// *service.TwoFactorService satisfies it.
type TwoFactorChallenger interface {
	Challenge(ctx context.Context, user *service.User, byPassword bool) (string, error)
}

// WithTwoFactor makes sign-in ask for a second factor from users who have
// one on (Slice 4.2).
func (h *UserHandler) WithTwoFactor(tf TwoFactorChallenger) *UserHandler {
	h.twoFactor = tf
	return h
}

// NewUserHandler creates a new user handler. Reset and verification tokens
// leave the process only inside sealed emails (ADR-040), never in a response
// or a log line.
func NewUserHandler(userService UserService, refreshService RefreshService, accessTokens AccessTokenRevoker, sessions SessionRevoker, tokenManager TokenManager, cfg *config.Config, log *zap.Logger) *UserHandler {
	return &UserHandler{
		userService:    userService,
		refreshService: refreshService,
		accessTokens:   accessTokens,
		sessions:       sessions,
		tokenManager:   tokenManager,
		refreshCookie:  cookie.NewRefreshCookie(cfg.AppEnv),
		deviceCookie:   cookie.NewDeviceCookie(cfg.AppEnv),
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

	userResp := userResponse(&user)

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
	h.signIn(w, r, &user, true)
}

// signIn finishes a first sign-in step (the password, or Google): a
// session, or with two-factor on (Slice 4.2) no session yet, only a
// short-lived challenge the second step completes.
func (h *UserHandler) signIn(w http.ResponseWriter, r *http.Request, user *service.User, byPassword bool) {
	// A disabled account (Slice 9.3) is told so only once it has proved
	// who it is; the session insert refuses it anyway.
	if user.Disabled {
		response.Error(w, httperr.FromService(service.ErrAccountDisabled, ""))
		return
	}
	if user.TwoFactorEnabled() && h.twoFactor != nil {
		token, chErr := h.twoFactor.Challenge(r.Context(), user, byPassword)
		if chErr != nil {
			response.Error(w, apperrors.Internal(chErr, "Failed to start two-factor sign-in."))
			return
		}
		methods := make([]string, 0, 3)
		if user.TOTPEnabled {
			methods = append(methods, "totp")
		}
		if user.EmailOTPEnabled {
			methods = append(methods, "email")
		}
		if user.PasskeysEnabled {
			methods = append(methods, "passkey")
		}
		response.Success(w, http.StatusOK, dto.MFAChallengeResponse{MFARequired: true, MFAToken: token, Methods: methods})
		return
	}
	h.issueSession(w, r, user)
}

// userResponse is a user as the API shows them.
func userResponse(u *service.User) dto.UserResponse {
	return dto.UserResponse{
		ID: u.ID.String(), Email: u.Email, FullName: u.FullName,
		EmailVerified: u.EmailVerified, CreatedAt: formatTime(u.CreatedAt),
		TwoFactorEnabled: u.TwoFactorEnabled(), HasPassword: u.HasPassword(),
		NotifyNewSignIn: u.NotifyNewSignIn, IsInstanceAdmin: u.IsInstanceAdmin,
	}
}

// issueSession signs user in and answers with the LoginResponse. Password
// sign-in and the two-factor step both end here.
func (h *UserHandler) issueSession(w http.ResponseWriter, r *http.Request, user *service.User) {
	session, err := h.newSession(w, r, user)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to sign in."))
		return
	}
	response.Success(w, http.StatusOK, session)
}

// newSession issues a refresh token (set in its HttpOnly cookie) and an
// access token for user, and returns the response body describing them.
func (h *UserHandler) newSession(w http.ResponseWriter, r *http.Request, user *service.User) (dto.LoginResponse, error) {
	refreshToken, err := h.refreshService.Issue(
		r.Context(),
		user.ID,
		h.cfg.JWTRefreshTTL,
		middleware.ClientIPFromContext(r.Context()),
		r.Header.Get("User-Agent"),
	)
	if err != nil {
		return dto.LoginResponse{}, err
	}
	accessToken, err := h.tokenManager.GenerateAccessToken(user.ID, &refreshToken.ID)
	if err != nil {
		return dto.LoginResponse{}, err
	}
	// Set the refresh-token cookie — HttpOnly; Secure; SameSite=Strict per
	// SECURITY.md §3.2 — through the owning cookie module.
	h.refreshCookie.Set(w, refreshToken.Token, h.cfg.JWTRefreshTTL)
	if h.signIns != nil {
		device := h.signIns.NoteSignIn(r.Context(), user, h.deviceCookie.Get(r),
			middleware.ClientIPFromContext(r.Context()), r.Header.Get("User-Agent"))
		h.deviceCookie.Set(w, device)
	}
	return dto.LoginResponse{
		AccessToken: accessToken,
		ExpiresAt:   formatTime(refreshToken.ExpiresAt),
		User:        userResponse(user),
	}, nil
}

// IssueCLISession signs user in for the CLI after a device login (Slice
// 8.2, ADR-066): an ordinary session, listed and revocable like a
// browser's, with both tokens in the body since the CLI has no cookies.
// A CLI is always a new device, so the person is told by email as for any
// sign-in from somewhere new.
func (h *UserHandler) IssueCLISession(r *http.Request, user *service.User) (dto.CLISessionResponse, error) {
	ip, ua := middleware.ClientIPFromContext(r.Context()), r.Header.Get("User-Agent")
	refreshToken, err := h.refreshService.Issue(r.Context(), user.ID, h.cfg.JWTRefreshTTL, ip, ua)
	if err != nil {
		return dto.CLISessionResponse{}, err
	}
	accessToken, err := h.tokenManager.GenerateAccessToken(user.ID, &refreshToken.ID)
	if err != nil {
		return dto.CLISessionResponse{}, err
	}
	if h.signIns != nil {
		h.signIns.NoteSignIn(r.Context(), user, "", ip, ua)
	}
	return dto.CLISessionResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken.Token,
		ExpiresAt:    formatTime(refreshToken.ExpiresAt),
		User:         userResponse(user),
	}, nil
}

// deadRefreshToken: the refresh failed because the token will never work
// again (unknown, expired, reused, or its account disabled, Slice 9.3).
func deadRefreshToken(err error) bool {
	return errors.Is(err, service.ErrInvalidRefreshToken) || errors.Is(err, service.ErrRefreshTokenReused) || errors.Is(err, service.ErrAccountDisabled)
}

// Refresh handles POST /api/v1/auth/refresh
// Implements token rotation: validates old token from cookie, revokes it, issues new tokens
func (h *UserHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	// Read the refresh token from the HttpOnly cookie, or for the CLI,
	// which has no cookies (Slice 8.2), from the body. A body token is
	// no ambient credential, so it needs no CSRF defense; it's answered
	// in the body and no cookie is touched.
	refreshToken := h.refreshCookie.Get(r)
	inBody := false
	if refreshToken == "" {
		var req dto.RefreshTokenRequest
		if r.Body != nil && json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) == nil && req.RefreshToken != "" {
			refreshToken, inBody = req.RefreshToken, true
		}
	}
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
		if !inBody && deadRefreshToken(err) {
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

	out := dto.RefreshTokenResponse{
		AccessToken: newAccessToken,
		ExpiresAt:   formatTime(newRefreshToken.ExpiresAt),
	}
	if inBody {
		out.RefreshToken = newRefreshToken.Token
	} else {
		// Rotate the refresh-token cookie with the newly issued token.
		h.refreshCookie.Set(w, newRefreshToken.Token, h.cfg.JWTRefreshTTL)
	}
	response.Success(w, http.StatusOK, out)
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

	userResp := userResponse(&user)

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

// RequestPasswordReset handles POST /api/v1/auth/password-reset/request
// Initiates the password reset flow by generating a reset token.
// For security, always returns success even if email doesn't exist.
func (h *UserHandler) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req dto.PasswordResetRequest
	if !bindJSON(w, r, &req) {
		return
	}

	// The service emails the link if the account exists and returns nil either
	// way, so the response can't be used to enumerate addresses (#44). Only a
	// failed lookup (the store is unreachable) is an error, and that fails for
	// every address alike.
	if err := h.userService.RequestPasswordReset(r.Context(), req.Email); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to request a password reset."))
		return
	}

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
// It emails a verification link if the address belongs to an unverified
// account. Enumeration-safe (#44), mirroring RequestPasswordReset: the
// response is identical whether or not the email belongs to an account.
func (h *UserHandler) RequestEmailVerification(w http.ResponseWriter, r *http.Request) {
	var req dto.EmailVerificationRequest
	if !bindJSON(w, r, &req) {
		return
	}

	if err := h.userService.RequestEmailVerification(r.Context(), req.Email); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to request a verification email."))
		return
	}

	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "If an account exists with this email, a verification link has been sent.",
	})
}

// ResendEmailVerification handles POST /api/v1/auth/email-verification/resend
// It emails the signed-in user a fresh verification link. Unlike the public
// request it can say what happened: 409 if the email is already verified,
// 429 with Retry-After within a minute of the last email (ADR-040).
func (h *UserHandler) ResendEmailVerification(w http.ResponseWriter, r *http.Request) {
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Could not get user from context"))
		return
	}

	if err := h.userService.ResendEmailVerification(r.Context(), userID); err != nil {
		setRetryAfter(w, err)
		response.Error(w, httperr.FromService(err, "Failed to send the verification email."))
		return
	}

	response.Success(w, http.StatusAccepted, map[string]any{
		messageKey: "Verification email sent.",
	})
}

// setRetryAfter sets Retry-After (whole seconds, rounded up) when err is an
// email cooldown.
func setRetryAfter(w http.ResponseWriter, err error) {
	var cooldown *service.EmailCooldownError
	if !errors.As(err, &cooldown) {
		return
	}
	secs := int64((cooldown.RetryAfter + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.FormatInt(secs, 10))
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

	userResp := userResponse(&user)

	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "Email verified successfully.",
		"user":     userResp,
	})
}
