package service

// SetSlugSuffixForTest replaces the random slug-suffix source so tests can
// force collisions deterministically.
func SetSlugSuffixForTest(s *WorkspaceService, suffix func() string) {
	s.randomSuffix = suffix
}
