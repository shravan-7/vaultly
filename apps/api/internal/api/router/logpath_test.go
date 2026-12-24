package router

import "testing"

func TestLoggedPath(t *testing.T) {
	token := "4f1c0e2b9a7d6c5e4f1c0e2b9a7d6c5e4f1c0e2b9a7d6c5e4f1c0e2b9a7d6c5e"
	for in, want := range map[string]string{
		"/api/v1/share/" + token:             "/api/v1/share/[redacted]",
		"/api/v1/share/" + token + "/unlock": "/api/v1/share/[redacted]/unlock",
		"/api/v1/share/":                     "/api/v1/share/",
		"/api/v1/share/unlock":               "/api/v1/share/unlock",
		"/api/v1/share-links/abc":            "/api/v1/share-links/abc",
		"/api/v1/vaults/v1/secrets/s1/share": "/api/v1/vaults/v1/secrets/s1/share",
		"/api/v1/health":                     "/api/v1/health",
	} {
		if got := loggedPath(in); got != want {
			t.Errorf("loggedPath(%q) = %q, want %q", in, got, want)
		}
	}
}
