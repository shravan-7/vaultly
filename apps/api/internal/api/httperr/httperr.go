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
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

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
	case errors.Is(err, service.ErrInvalidPasswordResetToken):
		return apperrors.InvalidAuth("Invalid or expired reset token.")
	case errors.Is(err, service.ErrInvalidEmailVerificationToken):
		return apperrors.InvalidAuth("Invalid or expired verification token.")
	default:
		for _, mapErr := range domainMappers {
			if appErr := mapErr(err); appErr != nil {
				return appErr
			}
		}
		return apperrors.Internal(err, internalMsg)
	}
}

// domainMappers map each domain's sentinels; each returns nil for errors that
// aren't its own, so FromService tries them in turn.
var domainMappers = []func(error) *apperrors.AppError{
	fromSessionError, fromAccountEmailError, fromAccountError, fromNotificationError, fromSignupError, fromTwoFactorError, fromPasskeyError, fromReverifyError, fromOAuthError, fromInviteError, fromMemberError, fromAccessRequestError, fromWorkspaceError, fromVaultError, fromSecretError, fromShareError, fromSecretRequestError, fromSavedFilterError, fromGroupError, fromAuditError, fromExportError, fromServiceAccountError, fromWebhookError, fromDeviceLoginError, fromInstanceAdminError,
}

// fromSessionError maps the errors of making and renewing a session.
func fromSessionError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrInvalidRefreshToken):
		return apperrors.InvalidAuth("Invalid or expired refresh token.")
	case errors.Is(err, service.ErrSignInSuperseded):
		return apperrors.New(apperrors.ErrInvalidAuth, "Your account changed while you were signing in. Sign in again.", http.StatusUnauthorized)
	case errors.Is(err, service.ErrRefreshTokenSuperseded):
		return apperrors.New(apperrors.ErrRefreshSuperseded, "This session was just refreshed elsewhere; retry.", http.StatusConflict)
	case errors.Is(err, service.ErrRefreshTokenReused):
		return apperrors.InvalidAuth("Refresh token was revoked. Please login again.")
	}
	return nil
}

// fromPasskeyError maps the passkey errors (Slice 12.2, ADR-082).
func fromPasskeyError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrPasskeyInvalid):
		return apperrors.ValidationError("That passkey wasn't accepted. Try another, or another way to confirm it's you.", "credential")
	case errors.Is(err, service.ErrPasskeyNeedsPassword):
		return apperrors.New(apperrors.ErrPasskeyNeedsPassword,
			"Your password has changed since you last used this passkey. Sign in with your email and new password, then use the passkey as the second step. After that it works on its own again.", http.StatusForbidden)
	case errors.Is(err, service.ErrPasskeyCeremonyExpired):
		return apperrors.ValidationError("That took too long. Try the passkey again.", "token")
	case errors.Is(err, service.ErrPasskeyName):
		return apperrors.ValidationError("Use a name of 1 to 64 characters.", "name")
	case errors.Is(err, service.ErrPasskeyExists):
		return apperrors.Conflict("That passkey is registered already.")
	case errors.Is(err, service.ErrPasskeyLimit):
		return apperrors.Conflict("You have as many passkeys as an account can. Remove one first.")
	case errors.Is(err, service.ErrPasskeysUnavailable):
		return apperrors.Conflict("Passkeys don't work on this address. They need a domain name.")
	case errors.Is(err, service.ErrPasskeyNotFound):
		return apperrors.NotFound("Passkey not found.")
	}
	return nil
}

// fromInstanceAdminError maps the admin area's errors (Slice 9.3, ADR-071).
func fromInstanceAdminError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrAccountDisabled):
		return apperrors.New(apperrors.ErrAccountDisabled, "This account is disabled. Ask an administrator of this Vaultly instance.", http.StatusForbidden)
	case errors.Is(err, service.ErrNotInstanceAdmin):
		return apperrors.Forbidden("Only an instance admin can do this.")
	case errors.Is(err, service.ErrAdminSelf):
		return apperrors.Forbidden("You can't do this to your own account. Another admin can.")
	case errors.Is(err, service.ErrTargetIsAdmin):
		return apperrors.Conflict("This person is an instance admin. Remove their admin role first.")
	case errors.Is(err, service.ErrNoChange):
		return apperrors.Conflict("The account is already so.")
	case errors.Is(err, service.ErrNoSecondFactor):
		return apperrors.Conflict("This account has no two-factor to reset.")
	}
	return nil
}

// fromTwoFactorError maps the two-factor errors (Slice 4.2, ADR-049). A
// spent or expired sign-in challenge is 401 like a wrong password: the way
// on is to sign in again.
func fromTwoFactorError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrInvalidTwoFactorCode):
		return apperrors.ValidationError("That code isn't right, or it was already used.", "code")
	case errors.Is(err, service.ErrMFAChallengeInvalid):
		return apperrors.InvalidAuth("This sign-in has expired. Sign in again.")
	case errors.Is(err, service.ErrTOTPNotPending):
		return apperrors.Conflict("Start the authenticator setup again.")
	case errors.Is(err, service.ErrTOTPAlreadyEnabled):
		return apperrors.Conflict("Two-factor authentication is already on.")
	case errors.Is(err, service.ErrTOTPNotEnabled):
		return apperrors.Conflict("Two-factor authentication is off.")
	case errors.Is(err, service.ErrEmailOTPAlreadyEnabled):
		return apperrors.Conflict("Email codes are already on.")
	case errors.Is(err, service.ErrEmailOTPNotEnabled):
		return apperrors.Conflict("Email codes are off for this account.")
	case errors.Is(err, service.ErrEmailCodeBudget):
		return apperrors.New(apperrors.ErrRateLimitExceeded, "Too many codes sent. Try again in an hour.", http.StatusTooManyRequests)
	default:
		var locked *service.EmailCodesLockedError
		if errors.As(err, &locked) {
			minutes := int(math.Ceil(time.Until(locked.Until).Minutes()))
			return apperrors.New(apperrors.ErrRateLimitExceeded,
				fmt.Sprintf("Too many wrong codes. Try again in %d minutes.", max(minutes, 1)), http.StatusTooManyRequests).WithField("code")
		}
		return nil
	}
}

// fromReverifyError maps the re-verification errors (Slice 4.4, ADR-051)
// and the owner and admin two-factor rule (Slice 4.5, ADR-052). A token
// that names no session is 401: refreshing gets one that does.
func fromReverifyError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrReverifyCodeRequired):
		return apperrors.ValidationError("Enter a code from your authenticator app or email, or a backup code.", "code")
	case errors.Is(err, service.ErrReverifyPasswordRequired):
		return apperrors.ValidationError("Enter your password.", "password")
	case errors.Is(err, service.ErrReverificationRequired):
		return apperrors.New(apperrors.ErrReverificationRequired, "Confirm it's you to continue.", http.StatusForbidden)
	case errors.Is(err, service.ErrSessionUnknown):
		return apperrors.Unauthorized("Sign in again to continue.")
	case errors.Is(err, service.ErrTwoFactorRequiredForRole):
		return apperrors.Conflict("You own or administer a workspace, so you must keep two-factor authentication on. Hand those roles over first, or turn on another method.")
	default:
		return nil
	}
}

// fromOAuthError maps the provider sign-in errors that answer API calls
// (Slice 4.6, ADR-053); the callback's own errors become redirects.
func fromOAuthError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrPasswordNotSet):
		return apperrors.New(apperrors.ErrPasswordNotSet,
			"Your account has no password yet. Set one in Settings → Security first.", http.StatusConflict)
	case errors.Is(err, service.ErrOAuthUnavailable):
		return apperrors.New(apperrors.ErrFeatureDisabled, "Signing in with this provider isn't available right now.", http.StatusServiceUnavailable)
	case errors.Is(err, service.ErrOAuthUnknownProvider):
		return apperrors.NotFound("No such sign-in provider.")
	case errors.Is(err, service.ErrOAuthFlowInvalid):
		return apperrors.New(apperrors.ErrOAuthFlowInvalid, "This sign-in has expired. Try again.", http.StatusBadRequest)
	case errors.Is(err, service.ErrOAuthAlreadyLinked):
		return apperrors.Conflict("That provider is already linked to your account.")
	case errors.Is(err, service.ErrOAuthNotLinked):
		return apperrors.NotFound("That provider isn't linked to your account.")
	case errors.Is(err, service.ErrOAuthLastSignInMethod):
		return apperrors.New(apperrors.ErrLastSignInMethod,
			"This is your only way to sign in. Set a password or link another account first, then unlink it.", http.StatusConflict)
	default:
		return nil
	}
}

// fromInviteError maps the invitation errors (Slice 2.5). A link that can't
// be accepted any more (used, canceled, replaced, expired, unknown) is one
// 404, so it says nothing about which.
func fromInviteError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrInviteNotFound):
		return apperrors.NotFound("This invite is no longer valid: it was used, canceled or replaced, or it expired.")
	case errors.Is(err, service.ErrInviteAlreadyOpen):
		return apperrors.Conflict("This address already has an open invite. Resend it instead.").WithField("email")
	case errors.Is(err, service.ErrAlreadyMember):
		return apperrors.Conflict("Already a member of this workspace.")
	case errors.Is(err, service.ErrInviteWrongAccount):
		return apperrors.Forbidden("This invite was sent to a different email address.")
	case errors.Is(err, service.ErrEmailNotVerified):
		return apperrors.New(apperrors.ErrEmailNotVerified, "Verify your email address first.", http.StatusForbidden)
	case errors.Is(err, service.ErrInviteRateLimited):
		return apperrors.New(apperrors.ErrRateLimitExceeded, "This workspace has sent too many invites. Try again in an hour.", http.StatusTooManyRequests)
	case errors.Is(err, service.ErrInvalidInviteEmail):
		return apperrors.ValidationError("Enter a valid email address.", "email")
	case errors.Is(err, service.ErrInvalidInviteRole):
		return apperrors.ValidationError("Role must be admin, member or viewer.", "role")
	case errors.Is(err, service.ErrInviteOpensEveryVault):
		return apperrors.ValidationError("Admins already open every vault.", "vaultIds")
	case errors.Is(err, service.ErrInviteTooManyVaults):
		return apperrors.ValidationError(fmt.Sprintf("Choose at most %d vaults.", service.InviteMaxVaults), "vaultIds")
	case errors.Is(err, service.ErrInviteEmailNotQueued):
		return apperrors.Internal(err, "The invite was saved, but its email couldn't be sent. Resend it from the list of open invites.")
	default:
		return nil
	}
}

// fromAccessRequestError maps the access request errors (Slice 3.2,
// ADR-045).
func fromAccessRequestError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrAccessRequestNotFound):
		return apperrors.NotFound("Access request not found.")
	case errors.Is(err, service.ErrAccessRequestNotPending):
		return apperrors.Conflict("This request was already decided or withdrawn.")
	case errors.Is(err, service.ErrAccessRequestDuplicate):
		return apperrors.Conflict("You already have a pending request for this vault.").WithField("vaultId")
	case errors.Is(err, service.ErrAccessRequestHasAccess):
		return apperrors.New(apperrors.ErrValidation, "You can already open this vault.", http.StatusUnprocessableEntity).WithField("vaultId")
	case errors.Is(err, service.ErrAccessRequestRequesterGone):
		return apperrors.New(apperrors.ErrValidation, "The requester is no longer a member of this workspace.", http.StatusUnprocessableEntity)
	case errors.Is(err, service.ErrAccessRequestRateLimited):
		return apperrors.New(apperrors.ErrRateLimitExceeded, "You've sent too many access requests. Try again in an hour.", http.StatusTooManyRequests)
	case errors.Is(err, service.ErrInvalidAccessRequestText):
		return apperrors.ValidationError(fmt.Sprintf("Keep it to %d characters.", service.AccessRequestTextMaxLen), "")
	case errors.Is(err, service.ErrInvalidAccessRequestStatus):
		return apperrors.ValidationError("Status must be pending, approved, rejected, withdrawn or expired.", "status")
	default:
		return nil
	}
}

// fromMemberError maps the member management errors (Slice 2.6).
func fromMemberError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrMemberNotFound):
		return apperrors.NotFound("That person isn't a member of this workspace.")
	case errors.Is(err, service.ErrCannotManageSelf):
		return apperrors.Forbidden("You can't change your own role or remove yourself. To go, leave the workspace.")
	case errors.Is(err, service.ErrOwnerRoleNotAssignable):
		return apperrors.ValidationError("Ownership moves only by transfer. Role must be admin, member or viewer.", "role")
	case errors.Is(err, service.ErrInvalidMemberRole):
		return apperrors.ValidationError("Role must be admin, member or viewer.", "role")
	case errors.Is(err, service.ErrTransferTarget):
		return apperrors.New(apperrors.ErrValidation, "Ownership can only go to an admin of this workspace. Make them an admin first.", http.StatusUnprocessableEntity).WithField("userId")
	case errors.Is(err, service.ErrTransferNameConflict):
		return apperrors.New(apperrors.ErrNameConflict,
			"The new owner already has a workspace with this name. Rename this workspace first, then transfer it.", http.StatusConflict)
	case errors.Is(err, service.ErrPasswordIncorrect):
		return apperrors.ValidationError("That password isn't right.", "password")
	case errors.Is(err, service.ErrPasswordAttemptsLocked):
		return apperrors.New(apperrors.ErrRateLimitExceeded, "Too many wrong passwords. Try again later, or reset your password.", http.StatusTooManyRequests)
	case errors.Is(err, service.ErrOwnerCannotLeave):
		return apperrors.Conflict("The owner can't leave. Transfer ownership to an admin first.")
	default:
		return nil
	}
}

// fromAccountError maps the account self-service errors (Slice 7.2).
func fromAccountError(err error) *apperrors.AppError {
	var shared *service.OwnsSharedWorkspacesError
	switch {
	case errors.As(err, &shared):
		names := make([]string, len(shared.Workspaces))
		for i := range shared.Workspaces {
			names[i] = shared.Workspaces[i].Name
		}
		return apperrors.New(apperrors.ErrOwnsSharedWorkspace,
			"You own workspaces other people belong to. Transfer them to an admin first: "+strings.Join(names, ", ")+".", http.StatusConflict)
	case errors.Is(err, service.ErrSessionNotFound):
		return apperrors.NotFound("Session not found.")
	case errors.Is(err, service.ErrEmailTaken):
		return apperrors.New(apperrors.ErrEmailTaken, "Another account already uses this email.", http.StatusConflict)
	case errors.Is(err, service.ErrEmailUnchanged):
		return apperrors.ValidationError("That's already your email.", "email")
	case errors.Is(err, service.ErrInvalidFullName):
		return apperrors.ValidationError("Enter a name of up to 100 characters.", "fullName")
	case errors.Is(err, service.ErrInvalidEmailChangeToken):
		return apperrors.New(apperrors.ErrBadRequest, "This link is invalid or has expired. Ask for a new one from your settings.", http.StatusBadRequest)
	default:
		return nil
	}
}

// fromAccountEmailError maps the account email errors (Slice 2.1).
func fromAccountEmailError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrEmailAlreadyVerified):
		return apperrors.Conflict("Your email is already verified.")
	case errors.As(err, new(*service.EmailCooldownError)):
		// The handler adds Retry-After; the message says it in words.
		return apperrors.New(apperrors.ErrRateLimitExceeded,
			"We just sent you an email. Wait a minute before asking for another.", http.StatusTooManyRequests)
	default:
		return nil
	}
}

// fromWorkspaceError maps the tenancy errors (Slice 1.2, 2.3). A workspace
// that exists but the caller isn't a member of (or whose role can't do the
// action) is 403; one that doesn't exist (or was deleted) is 404.
func fromWorkspaceError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrWorkspaceNotFound):
		return apperrors.NotFound("Workspace not found.")
	case errors.Is(err, service.ErrForbidden):
		// The role check (ADR-042): a member, but not one allowed to do this.
		return apperrors.Forbidden("You don't have permission to do that.")
	case errors.Is(err, service.ErrWorkspaceForbidden):
		return apperrors.New(apperrors.ErrWorkspaceAccessDenied, "You don't have access to this workspace.", http.StatusForbidden)
	case errors.As(err, new(*service.IPNotAllowedError)), errors.As(err, new(*service.InvalidIPRangeError)),
		errors.Is(err, service.ErrIPAllowlistLocksOut), errors.Is(err, service.ErrTooManyIPRanges):
		return fromIPAllowlistError(err)
	case errors.Is(err, service.ErrWorkspaceSlugTaken):
		return apperrors.Conflict("That workspace address is already taken.").WithField("slug")
	case errors.Is(err, service.ErrWorkspaceNameTaken):
		return apperrors.Conflict("You already have a workspace with this name.").WithField("name")
	case errors.Is(err, service.ErrInvalidWorkspaceName):
		return apperrors.ValidationError(
			fmt.Sprintf("Name must be 1 to %d characters, with no control characters.", service.WorkspaceNameMaxLen), "name",
		)
	case errors.Is(err, service.ErrInvalidWorkspaceRole):
		return apperrors.ValidationError("Role must be one of: owner, admin, member, viewer.", "role")
	case errors.Is(err, service.ErrInvalidWorkspaceSlug):
		return apperrors.ValidationError(fmt.Sprintf("Address must be %d to %d lowercase letters, digits, and single hyphens.",
			service.WorkspaceSlugMinLen, service.WorkspaceSlugMaxLen), "slug")
	default:
		return nil
	}
}

// fromIPAllowlistError maps the IP allowlist errors (Slice 12.3, ADR-083).
func fromIPAllowlistError(err error) *apperrors.AppError {
	var (
		blocked *service.IPNotAllowedError
		bad     *service.InvalidIPRangeError
	)
	switch {
	case errors.As(err, &blocked):
		from := "an unknown address"
		if blocked.IP != "" {
			from = blocked.IP
		}
		if blocked.Owned != "" {
			return apperrors.New(apperrors.ErrIPNotAllowed,
				"Your workspace "+blocked.Owned+" would be deleted too, and it can't be used from your network. You're connecting from "+from+".", http.StatusForbidden)
		}
		return apperrors.New(apperrors.ErrIPNotAllowed,
			"This workspace can't be used from your network. You're connecting from "+from+".", http.StatusForbidden)
	case errors.As(err, &bad):
		field := "people"
		if bad.ServiceAccounts {
			field = "serviceAccounts"
		}
		return apperrors.ValidationError(fmt.Sprintf("%q isn't an IP address or range, like 203.0.113.0/24.", bad.Value), field)
	case errors.Is(err, service.ErrTooManyIPRanges):
		return apperrors.ValidationError(fmt.Sprintf("A list can have %d ranges.", service.MaxIPRanges), "")
	default:
		return apperrors.ValidationError("This list would lock you out: add the address you're connecting from.", "people")
	}
}

// fromVaultError maps the vault errors (Slice 1.3) and the vault access
// errors (Slice 3.1, ADR-044). A vault in the caller's workspace that they
// can't open is 403 vault_access_denied; one outside it stays 404.
func fromVaultError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrVaultNotFound):
		return apperrors.NotFound("Vault not found.")
	case errors.Is(err, service.ErrVaultAccessDenied):
		return apperrors.New(apperrors.ErrVaultAccessDenied, "You don't have access to this vault.", http.StatusForbidden)
	case errors.Is(err, service.ErrVaultGrantNotFound):
		return apperrors.NotFound("That person has no access grant for this vault.")
	case errors.Is(err, service.ErrTrashNotReady):
		return apperrors.Conflict("Not all of these can be deleted for good yet. Each has to be in the trash for a day, and a vault's exports have to have ended.")
	case errors.Is(err, service.ErrVaultGrantExists):
		return apperrors.Conflict("That person already has access to this vault.").WithField("userId")
	case errors.Is(err, service.ErrVaultGrantFullAccess):
		return apperrors.New(apperrors.ErrValidation, "Owners and admins already open every vault.", http.StatusUnprocessableEntity).WithField("userId")
	case errors.Is(err, service.ErrInvalidGrantExpiry):
		return apperrors.ValidationError("Expiry must be in the future and within a year.", "expiresAt")
	case errors.Is(err, service.ErrVaultNameTaken):
		return apperrors.Conflict("This workspace already has a vault with this name.").WithField("name")
	case errors.Is(err, service.ErrInvalidVaultName):
		return apperrors.ValidationError(fmt.Sprintf("Name must be 1 to %d characters on one line.", service.VaultNameMaxLen), "name")
	case errors.Is(err, service.ErrInvalidVaultDescription):
		return apperrors.ValidationError(
			fmt.Sprintf("Description must be at most %d characters.", service.VaultDescriptionMaxLen), "description",
		)
	case errors.Is(err, service.ErrInvalidVaultColor):
		return apperrors.ValidationError("Color must be a hex color like #6366f1.", "color")
	default:
		return nil
	}
}

// fromSecretError maps the secret errors (Slice 1.4). A decrypt failure is
// a 500 with a generic message: the client learns nothing about why.
func fromSecretError(err error) *apperrors.AppError {
	var verr *service.SecretValidationError
	switch {
	case errors.Is(err, service.ErrOwnKnownSecrets):
		return apperrors.New(apperrors.ErrForbidden, "Someone else has to mark your own secrets as done.", http.StatusForbidden)
	case errors.Is(err, service.ErrSecretNotFound):
		return apperrors.NotFound("Secret not found.")
	case errors.Is(err, service.ErrSecretFieldNotFound):
		return apperrors.NotFound("This secret has no field by that name.").WithField("field")
	case errors.As(err, &verr):
		// "fields.password: is required" — the field leads, as in `details`.
		return apperrors.ValidationError(verr.Error(), verr.Field)
	case errors.Is(err, service.ErrSecretVersionNotFound):
		return apperrors.NotFound("Version not found.")
	case errors.Is(err, service.ErrVersionAlreadyCurrent):
		return apperrors.Conflict("That version is already the current one.")
	case errors.Is(err, service.ErrSecretDecrypt):
		return apperrors.Internal(err, "The secret could not be decrypted.")
	default:
		return nil
	}
}

// fromExportError maps the vault export errors (Slice 6.6).
func fromExportError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrInvalidExportFormat):
		return apperrors.ValidationError("Format must be zip or env.", "format")
	case errors.Is(err, service.ErrExportInProgress):
		return apperrors.New(apperrors.ErrExportInProgress, "An export of this vault is already being prepared. You'll get an email when it's ready.", http.StatusConflict)
	case errors.Is(err, service.ErrExportNotFound):
		return apperrors.NotFound("Export not found. Exports are deleted after 7 days.")
	case errors.Is(err, service.ErrExportNotReady):
		return apperrors.New(apperrors.ErrExportNotReady, "This export isn't ready.", http.StatusConflict)
	case errors.Is(err, service.ErrExportLinkInvalid):
		return apperrors.New(apperrors.ErrExportLinkInvalid, "This download link is invalid or has expired. Get a new one from Vaultly.", http.StatusGone)
	default:
		return nil
	}
}

// fromShareError maps the share link errors (Slice 1.8). Revoked and expired
// look the same to a recipient (410 share_link_expired).
func fromShareError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrSharingDisabled):
		return apperrors.New(apperrors.ErrFeatureDisabled, "Share links are turned off on this instance.", http.StatusForbidden)
	case errors.Is(err, service.ErrShareLinkNotFound):
		return apperrors.NotFound("This share link doesn't exist.")
	case errors.Is(err, service.ErrShareLinkExpired):
		return apperrors.New(apperrors.ErrShareLinkExpired, "This share link has expired or been revoked.", http.StatusGone)
	case errors.Is(err, service.ErrShareLinkLifetimeLocked):
		return apperrors.New(apperrors.ErrShareLinkLocked, "This share link is locked after too many wrong passwords. Ask the sender for a new one.", http.StatusGone)
	case errors.Is(err, service.ErrShareLinkExhausted):
		return apperrors.New(apperrors.ErrShareLinkExhausted, "This share link has no views left.", http.StatusGone)
	case errors.Is(err, service.ErrShareLinkWrongPassword):
		return apperrors.InvalidAuth("Wrong password.")
	case errors.Is(err, service.ErrShareLinkNeedsUnlock):
		return apperrors.InvalidAuth("Enter the link's password first.")
	case errors.Is(err, service.ErrShareLinkLocked):
		return apperrors.New(apperrors.ErrAccountLocked, "Too many wrong passwords. Try again later.", http.StatusUnauthorized)
	case errors.Is(err, service.ErrShareLinkNotProtected):
		return apperrors.ValidationError("This link has no password.", "password")
	case errors.Is(err, service.ErrSecretExpired):
		return apperrors.New(apperrors.ErrSecretExpired, "This secret has expired; give it a new expiry date before sharing it.", http.StatusUnprocessableEntity)
	default:
		return nil
	}
}

// fromGroupError maps the group errors (ADR-090).
func fromGroupError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrGroupNotFound):
		return apperrors.NotFound("Group not found.")
	case errors.Is(err, service.ErrGroupNameTaken):
		return apperrors.Conflict("This workspace already has a group with this name.").WithField("name")
	case errors.Is(err, service.ErrInvalidGroupName):
		return apperrors.ValidationError(fmt.Sprintf("Name must be 1 to %d characters on one line.", service.GroupNameMaxLen), "name")
	case errors.Is(err, service.ErrGroupLimit):
		return apperrors.New(apperrors.ErrValidation,
			fmt.Sprintf("A workspace can have %d groups. Delete one first.", service.GroupLimit), http.StatusUnprocessableEntity)
	default:
		return nil
	}
}

// fromSecretRequestError maps the secret request errors (ADR-092).
func fromSecretRequestError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrSecretRequestNotFound):
		return apperrors.NotFound("This request doesn't exist.")
	case errors.Is(err, service.ErrSecretRequestEnded):
		return apperrors.New(apperrors.ErrShareLinkExpired, "This link has been used, has expired or was withdrawn.", http.StatusGone)
	default:
		return nil
	}
}

// fromSavedFilterError maps the saved filter (Slice 5.5) and favorite errors.
func fromSavedFilterError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrSavedFilterNotFound):
		return apperrors.NotFound("Saved filter not found.")
	case errors.Is(err, service.ErrSavedFilterExists):
		return apperrors.Conflict("You already have a saved filter with this name here.")
	case errors.Is(err, service.ErrVaultPinLimit):
		return apperrors.New(apperrors.ErrValidation,
			fmt.Sprintf("You can pin %d vaults per workspace. Unpin one first.", service.VaultPinLimit), http.StatusUnprocessableEntity)
	case errors.Is(err, service.ErrFavoriteLimit):
		return apperrors.New(apperrors.ErrValidation,
			fmt.Sprintf("You can have %d favorites per workspace. Remove one first.", service.FavoriteLimit), http.StatusUnprocessableEntity)
	case errors.Is(err, service.ErrSavedFilterLimit):
		return apperrors.New(apperrors.ErrValidation, "You can keep 25 saved filters per workspace. Delete one first.", http.StatusUnprocessableEntity)
	default:
		return nil
	}
}

// fromAuditError maps the audit log errors (Slice 1.7).
func fromAuditError(err error) *apperrors.AppError {
	if errors.Is(err, service.ErrInvalidAuditCursor) {
		return apperrors.ValidationError("The cursor is invalid; start again from the first page.", "cursor")
	}
	return nil
}

// fromSignupError maps the signup policy's refusals (ADR-056): 403, each
// with its own code so the sign-up page can say what to do.
func fromSignupError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrSignupClosed):
		return apperrors.New(apperrors.ErrSignupClosed, "This instance isn't taking new accounts. Ask its administrator.", http.StatusForbidden)
	case errors.Is(err, service.ErrSignupInviteRequired):
		return apperrors.New(apperrors.ErrSignupInviteRequired, "This instance is invite-only. Sign up with the address your invitation was sent to.", http.StatusForbidden)
	case errors.Is(err, service.ErrSignupDomainNotAllowed):
		return apperrors.New(apperrors.ErrSignupDomainNotAllowed, "This instance only takes accounts from certain email domains.", http.StatusForbidden)
	case errors.Is(err, service.ErrSSORequired):
		// Single sign-on (ADR-072): refusing a password, another provider,
		// a new account that isn't the provider's, or unlinking it.
		return apperrors.New(apperrors.ErrSSORequired, "This account signs in through single sign-on, which this instance requires.", http.StatusForbidden)
	}
	return nil
}

// fromServiceAccountError maps the service account errors (Slice 8.1).
func fromServiceAccountError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrServiceAccountNotFound):
		return apperrors.NotFound("Service account not found.")
	case errors.Is(err, service.ErrServiceAccountName):
		return apperrors.ValidationError(fmt.Sprintf("Give the service account a name of up to %d characters.", service.ServiceAccountNameMax), "name")
	case errors.Is(err, service.ErrServiceAccountNameTaken):
		return apperrors.Conflict("A service account with this name already exists.").WithField("name")
	case errors.Is(err, service.ErrServiceAccountRole):
		return apperrors.ValidationError("A service account is a member or a reader.", "role")
	case errors.Is(err, service.ErrServiceTokenName):
		return apperrors.ValidationError(fmt.Sprintf("Give the token a name of up to %d characters.", service.ServiceTokenNameMax), "name")
	case errors.Is(err, service.ErrServiceTokenExpiry):
		return apperrors.ValidationError("A token expires in the future, at most a year from now.", "expiresAt")
	case errors.Is(err, service.ErrServiceTokenLimit):
		return apperrors.Conflict(fmt.Sprintf("A service account has at most %d live tokens. Revoke one first.", service.ServiceTokenMaxLive))
	case errors.Is(err, service.ErrServiceTokenNotFound):
		return apperrors.NotFound("Token not found.")
	}
	return nil
}

// fromWebhookError maps the webhook errors (Slice 10.2, ADR-074).
func fromWebhookError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrWebhookNotFound):
		return apperrors.NotFound("Webhook not found.")
	case errors.Is(err, service.ErrWebhookName):
		return apperrors.ValidationError(fmt.Sprintf("Give the webhook a name of up to %d characters.", service.WebhookNameMax), "name")
	case errors.Is(err, service.ErrWebhookURL):
		return apperrors.ValidationError("Enter a full https:// URL, without a user name, password or #fragment.", "url")
	case errors.Is(err, service.ErrWebhookAddress):
		return apperrors.ValidationError("Webhooks can't reach this address. Whoever runs this Vaultly can allow its network with WEBHOOK_ALLOWED_NETWORKS.", "url")
	case errors.Is(err, service.ErrWebhookEvents):
		return apperrors.ValidationError("Choose at least one event from the list.", "events")
	case errors.Is(err, service.ErrWebhookFormat):
		return apperrors.ValidationError("Choose json, slack, discord or teams.", "format")
	case errors.Is(err, service.ErrWebhookUnsigned):
		return apperrors.Conflict("Chat webhooks aren't signed, so there's no secret to replace.")
	case errors.Is(err, service.ErrWebhookLimit):
		return apperrors.Conflict(fmt.Sprintf("A workspace has at most %d webhooks. Delete one first.", service.WebhookMaxPerSpace))
	case errors.Is(err, service.ErrWebhookDeliveryNotFound):
		return apperrors.NotFound("Delivery not found.")
	case errors.Is(err, service.ErrWebhookDeliveryPending):
		return apperrors.Conflict("This delivery is still being sent.")
	case errors.Is(err, service.ErrWebhookOff):
		return apperrors.Conflict("The webhook is off. Turn it on first.")
	}
	return nil
}

// fromDeviceLoginError maps the CLI's browser sign-in (Slice 8.2, ADR-066).
// Polling answers are 400s with RFC 8628's codes, which the CLI acts on.
func fromDeviceLoginError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrDeviceLoginNotFound):
		return apperrors.NotFound("This code doesn't match a sign-in waiting for approval. It may have expired: run vaultly login again.")
	case errors.Is(err, service.ErrDeviceLoginPending):
		return apperrors.New(apperrors.ErrAuthorizationPending, "Waiting for approval in the browser.", http.StatusBadRequest)
	case errors.Is(err, service.ErrDeviceLoginSlowDown):
		return apperrors.New(apperrors.ErrSlowDown, "Polling too often; wait longer between requests.", http.StatusBadRequest)
	case errors.Is(err, service.ErrDeviceLoginDenied):
		return apperrors.New(apperrors.ErrAccessDenied, "The sign-in was denied in the browser.", http.StatusBadRequest)
	case errors.Is(err, service.ErrDeviceLoginExpired):
		return apperrors.New(apperrors.ErrExpiredToken, "The sign-in code expired. Run vaultly login again.", http.StatusBadRequest)
	}
	return nil
}

// fromNotificationError maps the notification center (Slice 10.1).
func fromNotificationError(err error) *apperrors.AppError {
	switch {
	case errors.Is(err, service.ErrNotificationNotFound):
		return apperrors.NotFound("Notification not found.")
	case errors.Is(err, service.ErrInvalidNotificationKind):
		return apperrors.ValidationError("Unknown notification kind.", "kind")
	case errors.Is(err, service.ErrNotificationEmailRequired):
		return apperrors.ValidationError("This email can't be turned off.", "email")
	default:
		return nil
	}
}
