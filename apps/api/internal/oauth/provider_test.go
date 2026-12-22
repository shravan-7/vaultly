package oauth

import "testing"

// A claim that's there decides; trust only fills in a missing one, and
// never overrides "false" (ADR-072).
func TestEmailVerified(t *testing.T) {
	cases := []struct {
		claim any
		trust bool
		want  bool
	}{
		{true, false, true},
		{"true", false, true},
		{false, true, false},
		{"false", true, false},
		{nil, false, false},
		{nil, true, true},
		{1, true, false},
	}
	for _, tc := range cases {
		if got := emailVerified(tc.claim, tc.trust); got != tc.want {
			t.Errorf("emailVerified(%v, %v) = %v, want %v", tc.claim, tc.trust, got, tc.want)
		}
	}
}
