package apperrors

import (
	"fmt"
	"net/http"
)

// ErrorCode represents a typed error code
type ErrorCode string

const (
	// General errors
	ErrBadRequest ErrorCode = "bad_request"
	ErrNotFound   ErrorCode = "not_found"
	ErrConflict   ErrorCode = "conflict"
	// ErrNameConflict: an ownership transfer would give the new owner two
	// workspaces with one name (Slice 2.7).
	ErrNameConflict ErrorCode = "name_conflict"
	ErrInternal     ErrorCode = "internal_error"
	ErrValidation   ErrorCode = "validation_error"
	// A body over the endpoint's limit, and a path that's there for other
	// methods.
	ErrRequestTooLarge  ErrorCode = "request_too_large"
	ErrMethodNotAllowed ErrorCode = "method_not_allowed"

	// Auth errors
	ErrUnauthorized     ErrorCode = "unauthorized"
	ErrTokenExpired     ErrorCode = "token_expired"
	ErrInvalidAuth      ErrorCode = "invalid_auth"
	ErrEmailNotVerified ErrorCode = "email_not_verified"
	Err2FARequired      ErrorCode = "2fa_required"
	ErrInvalid2FACode   ErrorCode = "invalid_2fa_code"
	ErrAccountLocked    ErrorCode = "account_locked"
	// ErrAccountDisabled: an instance admin disabled the account (Slice 9.3).
	ErrAccountDisabled ErrorCode = "account_disabled"
	// ErrIPNotAllowed: the workspace can't be used from this address (Slice
	// 12.3, ADR-083).
	ErrIPNotAllowed ErrorCode = "ip_not_allowed"
	// ErrPasskeyNeedsPassword: the password changed; the passkey must follow it
	// once as the second step (Slice 12.2, ADR-082).
	ErrPasskeyNeedsPassword ErrorCode = "passkey_needs_password"
	// ErrReverificationRequired: a sensitive action needs the password or a
	// code again (Slice 4.4, ADR-051).
	ErrReverificationRequired ErrorCode = "reverification_required"
	// ErrTwoFactorRequired: owners and admins must turn on two-factor
	// authentication first (Slice 4.5, ADR-052).
	ErrTwoFactorRequired ErrorCode = "two_factor_required"
	// ErrRefreshSuperseded: another request just rotated this refresh token;
	// retry with the cookie it set (ADR-037).
	ErrRefreshSuperseded ErrorCode = "refresh_superseded"
	// ErrPasswordNotSet: the account signed up with Google and has no
	// password to check yet (Slice 4.6, ADR-053).
	ErrPasswordNotSet ErrorCode = "password_not_set"
	// ErrOAuthFlowInvalid: a Google sign-in's hand-off is spent, expired, or
	// from another browser (Slice 4.6).
	ErrOAuthFlowInvalid ErrorCode = "oauth_flow_invalid"
	// ErrLastSignInMethod: unlinking would leave no way to sign in.
	ErrLastSignInMethod ErrorCode = "last_sign_in_method"
	// Signup refusals (ADR-056): the instance is closed, invite-only, or
	// limited to some email domains.
	ErrSignupClosed           ErrorCode = "signup_closed"
	ErrSSORequired            ErrorCode = "sso_required"
	ErrSignupInviteRequired   ErrorCode = "signup_invite_required"
	ErrSignupDomainNotAllowed ErrorCode = "signup_domain_not_allowed"

	// Account self-service (Slice 7.2): an account that owns workspaces
	// others belong to can't be deleted until they're transferred, and an
	// email change needs an address no other account uses.
	ErrOwnsSharedWorkspace ErrorCode = "owns_shared_workspace"
	ErrEmailTaken          ErrorCode = "email_taken"

	// Device login polling (Slice 8.2, ADR-066), as RFC 8628 names them:
	// keep polling, poll less often, the person said no, start again.
	ErrAuthorizationPending ErrorCode = "authorization_pending"
	ErrSlowDown             ErrorCode = "slow_down"
	ErrAccessDenied         ErrorCode = "access_denied"
	ErrExpiredToken         ErrorCode = "expired_token"

	// Permission errors
	ErrForbidden         ErrorCode = "forbidden"
	ErrVaultAccessDenied ErrorCode = "vault_access_denied"
	// ErrWorkspaceAccessDenied: not a live member of the workspace (never
	// was, or was removed or left), as opposed to a member whose role
	// doesn't allow an action (ErrForbidden). The web app drops a workspace
	// it gets this for (Slice 2.6).
	ErrWorkspaceAccessDenied ErrorCode = "workspace_access_denied"

	// Resource errors
	ErrShareLinkExpired   ErrorCode = "share_link_expired"
	ErrShareLinkExhausted ErrorCode = "share_link_exhausted"
	ErrShareLinkLocked    ErrorCode = "share_link_locked"
	ErrSecretExpired      ErrorCode = "secret_expired"
	// Vault exports (Slice 6.6): one is already being prepared, it isn't
	// ready (or failed), or a download link is forged or expired.
	ErrExportInProgress  ErrorCode = "export_in_progress"
	ErrExportNotReady    ErrorCode = "export_not_ready"
	ErrExportLinkInvalid ErrorCode = "export_link_invalid"

	// Rate limiting
	ErrRateLimitExceeded ErrorCode = "rate_limit_exceeded"

	// Feature flags
	ErrFeatureDisabled ErrorCode = "feature_disabled"

	// Live updates (Slice 10.5): refusals of the stream alone. The app
	// goes on polling.
	ErrLiveUnavailable ErrorCode = "live_updates_unavailable"
	ErrTooManyStreams  ErrorCode = "too_many_streams"
)

// AppError represents an application error with additional context
type AppError struct {
	Code       ErrorCode
	Message    string
	HTTPStatus int
	Err        error
	Field      string
}

// Error renders the error for logging and standard-error use. It includes the
// Message (the human text) — previously only the Code and any wrapped cause
// were shown, so logging an *AppError dropped its most useful field. The Code
// always prefixes so the typed value is still machine-greppable; Unwrap
// (below) preserves errors.Is matching on the wrapped cause.
func (e *AppError) Error() string {
	switch {
	case e.Err != nil && e.Message != "":
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	case e.Err != nil:
		return fmt.Sprintf("%s: %v", e.Code, e.Err)
	case e.Message != "":
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	default:
		return string(e.Code)
	}
}

// Unwrap returns the underlying error
func (e *AppError) Unwrap() error {
	return e.Err
}

// New creates a new AppError
func New(code ErrorCode, message string, status int) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: status,
	}
}

// Wrap wraps an existing error with an error code
func Wrap(code ErrorCode, err error, message string) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: http.StatusInternalServerError,
		Err:        err,
	}
}

// WithField returns a copy of the error with a field attached
func (e *AppError) WithField(field string) *AppError {
	return &AppError{
		Code:       e.Code,
		Message:    e.Message,
		HTTPStatus: e.HTTPStatus,
		Err:        e.Err,
		Field:      field,
	}
}

// Common error constructors
func BadRequest(message string) *AppError {
	return New(ErrBadRequest, message, http.StatusBadRequest)
}

func NotFound(message string) *AppError {
	return New(ErrNotFound, message, http.StatusNotFound)
}

func Conflict(message string) *AppError {
	return New(ErrConflict, message, http.StatusConflict)
}

func Unauthorized(message string) *AppError {
	return New(ErrUnauthorized, message, http.StatusUnauthorized)
}

// InvalidAuth carries the invalid_auth code used for authentication failures
// (rejected credentials, expired/invalid tokens). It is distinct from
// Unauthorized, which carries the unauthorized code used by middleware for
// missing/malformed tokens. The split is preserved as-is — see ADR-016.
func InvalidAuth(message string) *AppError {
	return New(ErrInvalidAuth, message, http.StatusUnauthorized)
}

func Forbidden(message string) *AppError {
	return New(ErrForbidden, message, http.StatusForbidden)
}

func Internal(err error, message string) *AppError {
	return Wrap(ErrInternal, err, message)
}

func ValidationError(message, field string) *AppError {
	return &AppError{
		Code:       ErrValidation,
		Message:    message,
		HTTPStatus: http.StatusBadRequest,
		Field:      field,
	}
}
