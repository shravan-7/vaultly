package dto

import "time"

// Two-factor authentication (Slice 4.2, ADR-049).

// MFAChallengeResponse answers a correct password for an account with
// two-factor on: no session yet, a token for POST /auth/2fa/verify.
type MFAChallengeResponse struct {
	MFARequired bool     `json:"mfaRequired"`
	MFAToken    string   `json:"mfaToken"`
	Methods     []string `json:"methods"`
}

// MFAVerifyRequest is POST /auth/2fa/verify: the challenge and a code from
// the authenticator, or a backup code.
type MFAVerifyRequest struct {
	MFAToken string `json:"mfaToken" validate:"required"`
	Code     string `json:"code" validate:"required,max=64"`
}

// TwoFactorStatusResponse is GET /auth/2fa.
type TwoFactorStatusResponse struct {
	TOTPEnabled     bool `json:"totpEnabled"`
	EmailEnabled    bool `json:"emailEnabled"`
	PasskeysEnabled bool `json:"passkeysEnabled"`
	BackupCodesLeft int  `json:"backupCodesLeft"`
}

// MFASendCodeRequest is POST /auth/2fa/email/send: email a code for this
// sign-in challenge (Slice 4.3).
type MFASendCodeRequest struct {
	MFAToken string `json:"mfaToken" validate:"required"`
}

// PasswordConfirmRequest carries the account password for a sensitive
// change.
type PasswordConfirmRequest struct {
	Password string `json:"password" validate:"required,max=256"`
}

// TOTPSetupResponse is a secret waiting for a confirming code.
type TOTPSetupResponse struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

// TwoFactorCodeRequest carries a code from the authenticator.
type TwoFactorCodeRequest struct {
	Code string `json:"code" validate:"required,max=64"`
}

// TwoFactorConfirmRequest carries the password and a code (or backup code).
type TwoFactorConfirmRequest struct {
	Password string `json:"password" validate:"required,max=256"`
	Code     string `json:"code" validate:"required,max=64"`
}

// BackupCodesRequest is TwoFactorConfirmRequest without the password for an
// account that has none (Slice 12.2).
type BackupCodesRequest struct {
	Password string `json:"password" validate:"max=256"`
	Code     string `json:"code" validate:"required,max=64"`
}

// TwoFactorChangedResponse follows turning two-factor on or off: every
// other session ended, so this client gets a fresh one. BackupCodes are
// shown once (on enable and regenerate).
type TwoFactorChangedResponse struct {
	BackupCodes []string       `json:"backupCodes,omitempty"`
	Session     *LoginResponse `json:"session,omitempty"`
}

// ReverifyRequest proves it's the account's owner before a sensitive action
// (Slice 4.4): the password, or a code when two-factor is on.
type ReverifyRequest struct {
	Password string `json:"password,omitempty" validate:"max=256"`
	Code     string `json:"code,omitempty" validate:"max=64"`
}

// ReverifyResponse says until when this session counts as re-verified.
type ReverifyResponse struct {
	VerifiedUntil time.Time `json:"verifiedUntil"`
}
