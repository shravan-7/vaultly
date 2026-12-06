package service

import "time"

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
