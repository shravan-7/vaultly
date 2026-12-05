// Package httperr adapts service-layer domain errors to HTTP-layer
// *apperrors.AppError carriers. It owns the single mapping from each service
// sentinel to its canonical HTTP status, error code, and message, so handlers
// no longer hand-pair http.StatusX with string(apperrors.ErrY) at every call
// site — the status↔code pairing is correct by construction.
//
// Services stay HTTP-agnostic (they return bare sentinels); this package is the
// only place that knows both the domain sentinels and the HTTP carrier. See
// ADR-016.
package httperr

import (
	"errors"
	"net/http"

	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
)

// FromService maps a service-layer error to its canonical *apperrors.AppError.
//
// internalMsg is used only when err is not a recognized business error — it
// becomes the 500 "internal_error" message, preserving each handler's
// operation-specific wording ("Failed to authenticate user.", etc.).
// Recognized errors ignore internalMsg and use their canonical message.
//
// For the rare case where a handler needs a non-canonical message for a known
// error (e.g. a security-specific phrasing), it constructs the *apperrors.AppError
// directly and passes it to response.Error, bypassing this resolver.
func FromService(err error, internalMsg string) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrUserAlreadyExists):
		return apperrors.Conflict("A user with this email already exists.")
	case errors.Is(err, service.ErrUserNotFound):
		return apperrors.NotFound("User not found")
	case errors.Is(err, service.ErrAccountLocked):
		// API_SPEC: 401 account_locked (ADR-027). The message points at the
		// way out that still works while locked: a password reset.
		return apperrors.New(apperrors.ErrAccountLocked, "Too many failed sign-in attempts. Try again later, or reset your password.", http.StatusUnauthorized)
	case errors.Is(err, service.ErrInvalidCredentials):
		return apperrors.InvalidAuth("Invalid email or password.")
	case errors.Is(err, service.ErrInvalidRefreshToken):
		return apperrors.InvalidAuth("Invalid or expired refresh token.")
	case errors.Is(err, service.ErrRefreshTokenReused):
		return apperrors.InvalidAuth("Refresh token was revoked. Please login again.")
	case errors.Is(err, service.ErrInvalidPasswordResetToken):
		return apperrors.InvalidAuth("Invalid or expired reset token.")
	case errors.Is(err, service.ErrInvalidEmailVerificationToken):
		return apperrors.InvalidAuth("Invalid or expired verification token.")
	default:
		return apperrors.Internal(err, internalMsg)
	}
}
