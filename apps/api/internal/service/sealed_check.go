package service

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// Checks that a sealed value opens with ring, for a restored backup
// (Slice 11.2): its key is there, and it belongs to its row. The plaintext
// goes nowhere.

// CheckSealedVersion checks a secret version's fields.
func CheckSealedVersion(ring *crypto.KeyRing, secretID, versionID uuid.UUID, sealed string) error {
	body, ok := cutSealedV2(sealed)
	if !ok {
		return fmt.Errorf("%w: unknown blob format", ErrRotationValue)
	}
	_, err := ring.Open(body, secretAAD(secretID, versionID))
	return err
}

// CheckSealedTOTP checks a user's TOTP secret.
func CheckSealedTOTP(ring *crypto.KeyRing, userID uuid.UUID, sealed string) error {
	_, err := ring.Open(sealed, totpAAD(userID))
	return err
}

// CheckSealedWebhook checks a webhook's URL and signing secret.
func CheckSealedWebhook(ring *crypto.KeyRing, id uuid.UUID, sealed string) error {
	_, err := ring.Open(sealed, webhookAAD(id))
	return err
}
