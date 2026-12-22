package dto

import "encoding/json"

// Passkeys (Slice 12.2, ADR-082).

// PasskeyPromptResponse is what the browser needs to ask for a passkey: the
// options for navigator.credentials, and the token to send the answer with.
type PasskeyPromptResponse struct {
	Token   string `json:"token"`
	Options any    `json:"options"`
}

// PasskeyResponse is a registered passkey.
type PasskeyResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Synced bool   `json:"synced"` // kept by a password manager on the person's devices
	// NeedsPassword: the password changed, so it signs in alone only after
	// following the new one once.
	NeedsPassword bool    `json:"needsPassword"`
	CreatedAt     string  `json:"createdAt"`
	LastUsedAt    *string `json:"lastUsedAt"`
}

// PasskeyListResponse is GET /auth/passkeys. Available is false when
// browsers can't use passkeys on this instance's address.
type PasskeyListResponse struct {
	Available bool              `json:"available"`
	Passkeys  []PasskeyResponse `json:"passkeys"`
}

// PasskeyAnswerRequest is the browser's answer to a prompt.
type PasskeyAnswerRequest struct {
	Token      string          `json:"token" validate:"required,max=128"`
	Credential json.RawMessage `json:"credential" validate:"required"`
}

// PasskeyRegisterRequest is a new passkey, with what to call it.
type PasskeyRegisterRequest struct {
	Token      string          `json:"token" validate:"required,max=128"`
	Credential json.RawMessage `json:"credential" validate:"required"`
	Name       string          `json:"name" validate:"max=256"`
}

// PasskeyRenameRequest is PATCH /auth/passkeys/{id}.
type PasskeyRenameRequest struct {
	Name string `json:"name" validate:"required,max=256"`
}

// MFAPasskeyRequest answers a sign-in challenge with a passkey.
type MFAPasskeyRequest struct {
	MFAToken   string          `json:"mfaToken" validate:"required"`
	Token      string          `json:"token" validate:"required,max=128"`
	Credential json.RawMessage `json:"credential" validate:"required"`
}

// PasskeyConfirmedResponse carries a code that stands for the passkey just
// used, once, wherever the account confirms with a code.
type PasskeyConfirmedResponse struct {
	Code string `json:"code"`
}
