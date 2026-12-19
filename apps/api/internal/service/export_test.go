package service

import (
	"time"

	"github.com/google/uuid"
)

// SetSlugSuffixForTest replaces the random slug-suffix source so tests can
// force collisions deterministically.
func SetSlugSuffixForTest(s *WorkspaceService, suffix func() string) {
	s.randomSuffix = suffix
}

// SetRefreshClockForTest replaces the refresh service's clock, so tests can
// step past the reuse grace window.
func SetRefreshClockForTest(s *RefreshTokenService, now func() time.Time) {
	s.now = now
}

// SealSecretFieldsForTest seals a blob as the service would, for tests that
// need one it wouldn't write (a malformed custom field list).
func SealSecretFieldsForTest(c SecretCipher, secretID, versionID uuid.UUID, fields SecretFields) (string, error) {
	return sealSecretFields(c, secretID, versionID, fields)
}
