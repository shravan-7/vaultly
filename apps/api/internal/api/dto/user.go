package dto

// RegisterRequest represents the user registration request body
type RegisterRequest struct {
	Email string `json:"email" validate:"required,email"`
	// Password must be 12–128 chars. The minimum is the strength policy; the
	// maximum is a sane length cap, not the hashing-DoS bound — Argon2id's cost
	// is set by its config-locked memory parameter (ARGON2_MEMORY_KIB), not by
	// input length (see ADR-018).
	Password string `json:"password" validate:"required,min=12,max=128"`
	FullName string `json:"fullName" validate:"required,min=1"`
}

// LoginRequest represents the user login request body
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// RefreshTokenRequest carries a refresh token in the body, for clients
// without cookies (the CLI, Slice 8.2); the browser sends its cookie.
type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken" validate:"required"`
}

// UserResponse represents the user data returned in responses
type UserResponse struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	FullName      string `json:"fullName"`
	EmailVerified bool   `json:"emailVerified"`
	CreatedAt     string `json:"createdAt"`
	// TwoFactorEnabled: a second factor is on. Owners and admins need one
	// (Slice 4.5).
	TwoFactorEnabled bool `json:"twoFactorEnabled"`
	// HasPassword: false for an account made with Google until its owner
	// sets one (Slice 4.6).
	HasPassword bool `json:"hasPassword"`
	// NotifyNewSignIn: a sign-in from a browser the account hasn't used
	// before is emailed (Slice 7.3).
	NotifyNewSignIn bool `json:"notifyNewSignIn"`
	// IsInstanceAdmin: the admin area is theirs (Slice 9.3).
	IsInstanceAdmin bool `json:"isInstanceAdmin"`
}

// RegisterResponse represents the successful registration response
type RegisterResponse struct {
	User    UserResponse `json:"user"`
	Message string       `json:"message"`
}

// LoginResponse represents the successful login response
// Note: RefreshToken is set via HttpOnly cookie, not in response body
type LoginResponse struct {
	AccessToken string       `json:"accessToken"`
	ExpiresAt   string       `json:"expiresAt"`
	User        UserResponse `json:"user"`
}

// RefreshTokenResponse represents the successful token refresh response
// Note: New RefreshToken is set via HttpOnly cookie, not in response body
type RefreshTokenResponse struct {
	AccessToken string `json:"accessToken"`
	ExpiresAt   string `json:"expiresAt"`
	// RefreshToken is the rotated token, only when the old one came in the
	// body (the CLI, Slice 8.2); the browser's stays in its cookie.
	RefreshToken string `json:"refreshToken,omitempty"`
}

// PasswordResetRequest represents the password reset request body
type PasswordResetRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// PasswordResetConfirmRequest represents the password reset confirmation request body
type PasswordResetConfirmRequest struct {
	Token    string `json:"token" validate:"required"`
	Password string `json:"password" validate:"required,min=12,max=128"`
}

// EmailVerificationRequest represents the email verification request body
type EmailVerificationRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// VerifyEmailRequest represents the email verification confirmation request body
type VerifyEmailRequest struct {
	Token string `json:"token" validate:"required"`
}

// UpdateProfileRequest changes the signed-in user's display name (Slice
// 7.2). The service trims it and caps it at 100 characters.
type UpdateProfileRequest struct {
	FullName string `json:"fullName" validate:"required,max=400"`
}

// ChangePasswordRequest sets a new password (Slice 7.2), behind
// re-verification. Same bounds as registration.
type ChangePasswordRequest struct {
	NewPassword string `json:"newPassword" validate:"required,min=12,max=128"`
}

// ChangeEmailRequest asks to move the account to a new address (Slice 7.2).
type ChangeEmailRequest struct {
	Email string `json:"email" validate:"required,email,max=254"`
}

// ConfirmEmailChangeRequest carries the token from the link sent to the
// new address.
type ConfirmEmailChangeRequest struct {
	Token string `json:"token" validate:"required"`
}

// SessionResponse is one of the caller's live sessions (Slice 7.3).
type SessionResponse struct {
	ID string `json:"id"`
	// Browser is "Firefox on Linux", from the user agent.
	Browser    string `json:"browser"`
	UserAgent  string `json:"userAgent"`
	IPAddress  string `json:"ipAddress"`
	StartedAt  string `json:"startedAt"`
	LastUsedAt string `json:"lastUsedAt"`
	// Current: the session asking.
	Current bool `json:"current"`
}

// PreferencesRequest sets the caller's account preferences (Slice 7.3).
type PreferencesRequest struct {
	NotifyNewSignIn *bool `json:"notifyNewSignIn" validate:"required"`
}
