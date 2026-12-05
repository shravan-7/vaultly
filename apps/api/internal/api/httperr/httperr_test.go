package httperr_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
)

// These tests pin the service→HTTP mapping at the resolver's interface. The
// handler tests (#4) cover only happy paths, so the API's error contract is
// load-bearing here: a silent status/code change would fail one of these cases.

func TestFromService_RecognizedBusinessErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   apperrors.ErrorCode
		wantMsg    string
	}{
		{"user already exists", service.ErrUserAlreadyExists, http.StatusConflict, apperrors.ErrConflict, "A user with this email already exists."},
		{"user not found", service.ErrUserNotFound, http.StatusNotFound, apperrors.ErrNotFound, "User not found"},
		{"invalid credentials", service.ErrInvalidCredentials, http.StatusUnauthorized, apperrors.ErrInvalidAuth, "Invalid email or password."},
		{"account locked", service.ErrAccountLocked, http.StatusUnauthorized, apperrors.ErrAccountLocked, "Too many failed sign-in attempts. Try again later, or reset your password."},
		{"invalid refresh token", service.ErrInvalidRefreshToken, http.StatusUnauthorized, apperrors.ErrInvalidAuth, "Invalid or expired refresh token."},
		{"reused refresh token", service.ErrRefreshTokenReused, http.StatusUnauthorized, apperrors.ErrInvalidAuth, "Refresh token was revoked. Please login again."},
		{"invalid reset token", service.ErrInvalidPasswordResetToken, http.StatusUnauthorized, apperrors.ErrInvalidAuth, "Invalid or expired reset token."},
		{"invalid verify token", service.ErrInvalidEmailVerificationToken, http.StatusUnauthorized, apperrors.ErrInvalidAuth, "Invalid or expired verification token."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ae := httperr.FromService(tc.err, "this fallback must be ignored for recognized errors")
			assert.Equal(t, tc.wantStatus, ae.HTTPStatus)
			assert.Equal(t, tc.wantCode, ae.Code)
			assert.Equal(t, tc.wantMsg, ae.Message, "recognized errors use their canonical message, not the fallback")
		})
	}
}

func TestFromService_UnknownErrorBecomesInternalWithFallbackMessage(t *testing.T) {
	boom := errors.New("disk on fire")

	ae := httperr.FromService(boom, "Failed to authenticate user.")

	assert.Equal(t, http.StatusInternalServerError, ae.HTTPStatus)
	assert.Equal(t, apperrors.ErrInternal, ae.Code)
	assert.Equal(t, "Failed to authenticate user.", ae.Message, "unknown errors use the handler's operation message")
	assert.ErrorIs(t, ae, boom, "the original error is wrapped for logging")
}

func TestFromService_SeesThroughWrapping(t *testing.T) {
	// A sentinel wrapped with %w must still resolve to its canonical mapping —
	// services may add context before returning errors, and errors.Is traverses it.
	wrapped := fmt.Errorf("context: %w", service.ErrUserAlreadyExists)
	ae := httperr.FromService(wrapped, "irrelevant")
	assert.Equal(t, http.StatusConflict, ae.HTTPStatus)
	assert.Equal(t, apperrors.ErrConflict, ae.Code)
}
