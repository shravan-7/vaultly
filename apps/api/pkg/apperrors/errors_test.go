package apperrors_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/shravan-7/vaultly/pkg/apperrors"
)

// Error() must surface the Message — logging an *AppError should carry the
// human text, not just the typed Code. Previously Message was dropped.
func TestAppError_Error_IncludesMessage(t *testing.T) {
	ae := apperrors.NotFound("user not found")
	s := ae.Error()
	assert.Contains(t, s, "user not found", "Error() must include Message")
	assert.Contains(t, s, string(apperrors.ErrNotFound), "Error() must include Code")
}

// Error() must also surface the wrapped cause alongside Message, while Unwrap
// keeps errors.Is working.
func TestAppError_Error_IncludesWrappedCause(t *testing.T) {
	cause := errors.New("connection refused")
	ae := apperrors.Internal(cause, "failed to reach db")
	s := ae.Error()
	assert.Contains(t, s, "failed to reach db")
	assert.Contains(t, s, "connection refused")
	assert.ErrorIs(t, ae, cause, "Unwrap must still expose the cause for errors.Is")
}
