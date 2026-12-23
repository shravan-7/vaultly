package config

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// notInCompose are the settings the self-hosted stack decides itself, or that
// only work in development.
var notInCompose = map[string]bool{
	"APP_PORT":                     true, // Caddy and the health check know it
	"GOOGLE_ISSUER_URL":            true,
	"GITHUB_URL":                   true,
	"GITHUB_API_URL":               true,
	"JWT_ACCESS_TOKEN_TTL_SECONDS": true,
}

// A setting in deploy/.env does something only if docker-compose.yml passes it
// on, and people find it only if ENV_VARS.md has it. A new one can't be
// forgotten in either.
func TestSettingsArePassedOnAndDocumented(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile("../../../../" + path) //nolint:gosec // the two names below
		require.NoError(t, err)
		return string(b)
	}
	compose, docs := read("deploy/docker-compose.yml"), read("docs/ENV_VARS.md")

	names := []string{"TRUSTED_PROXIES", "APP_CORS_ORIGINS", "SIGNUP_ALLOWED_DOMAINS", "WEBHOOK_ALLOWED_NETWORKS"}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[Config]()) {
		if name := f.Tag.Get("env"); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	require.Greater(t, len(names), 60)
	for _, name := range names {
		if !strings.Contains(docs, "`"+name+"`") {
			t.Errorf("%s isn't in docs/ENV_VARS.md", name)
		}
		if !notInCompose[name] && !strings.Contains(compose, "\n  "+name+": ") && !strings.Contains(compose, "\n      "+name+": ") {
			t.Errorf("deploy/docker-compose.yml doesn't pass %s on; add it there, or to notInCompose", name)
		}
	}
}
