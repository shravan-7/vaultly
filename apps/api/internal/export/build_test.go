package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var exportedAt = time.Date(2026, 12, 14, 10, 30, 0, 0, time.UTC)

func sampleSecrets() []Secret {
	return []Secret{
		{Label: "Stripe live key", Type: "api_key", Fields: map[string]string{"key": "sk_live_123"}},
		{Label: "stripe-live key!", Type: "api_key", Fields: map[string]string{"key": "has space $HOME \"q\"\nline"}},
		{Label: "3scale token", Type: "api_key", Fields: map[string]string{"key": ""}},
		{Label: "Prod env", Type: "env_file", Fields: map[string]string{"content": "A=1\r\nB=2\n\n"}},
		{Label: "DB", Type: "database_credential", Fields: map[string]string{"host": "db", "password": "pw"}},
		{Label: "Deploy key", Type: "ssh_key", Fields: map[string]string{"privateKey": "-----BEGIN-----"}},
	}
}

func TestBuildEnv(t *testing.T) {
	env := string(BuildEnv("Production\nvault", sampleSecrets(), exportedAt))
	assert.Contains(t, env, "# Vaultly export of Production vault, 14 Dec 2026 10:30 UTC\n")
	assert.Contains(t, env, "2 other secret(s) left out")
	assert.Contains(t, env, "\nSTRIPE_LIVE_KEY=sk_live_123\n")
	assert.Contains(t, env, "\nSTRIPE_LIVE_KEY_2=\"has space \\$HOME \\\"q\\\"\\nline\"\n", "a clashing name is made unique, the value quoted")
	assert.Contains(t, env, "\n_3SCALE_TOKEN=\"\"\n", "names can't start with a digit; empty values are quoted")
	assert.Contains(t, env, "# --- Prod env ---\nA=1\nB=2\n")
	for value, want := range map[string]string{
		"sk_live-1.2:3@x%y+z,w/v": "sk_live-1.2:3@x%y+z,w/v",
		"a;rm -rf ~":              `"a;rm -rf ~"`,
		"$(id)":                   `"\$(id)"`,
		"`id`":                    "\"\\`id\\`\"",
		"a|b&c>d<e*f?g!h{i}j(k)":  `"a|b&c>d<e*f?g!h{i}j(k)"`,
	} {
		assert.Equal(t, want, envQuote(value), value)
	}
	assert.NotContains(t, env, "pw", "other types are left out")
	assert.NotContains(t, env, "BEGIN")
	for _, line := range strings.Split(env, "\n") {
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "A=") || strings.HasPrefix(line, "B=") {
			continue
		}
		assert.Regexp(t, `^[A-Z_][A-Z0-9_]*=`, line)
	}
}

// A numbered name is never one another secret's label already gave.
func TestBuildEnv_NamesNeverClash(t *testing.T) {
	labels := []string{"A", "A 2", "A", "a"}
	secrets := make([]Secret, len(labels))
	for i, label := range labels {
		secrets[i] = Secret{Label: label, Type: typeAPIKey, Fields: map[string]string{"key": "x"}}
	}
	env := string(BuildEnv("V", secrets, exportedAt))
	for _, name := range []string{"A", "A_2", "A_3", "A_4"} {
		assert.Equal(t, 1, strings.Count(env, "\n"+name+"=x\n"), name)
	}
}

func TestBuildZipEntries(t *testing.T) {
	entries, err := BuildZipEntries(&Document{
		Format: "vaultly-export/v1", Vault: "Production", Workspace: "Acme", ExportedAt: exportedAt, Secrets: sampleSecrets(),
	})
	require.NoError(t, err)
	names := map[string][]byte{}
	for _, e := range entries {
		names[e.Name] = e.Data
	}
	require.Contains(t, names, "secrets.json")
	require.Contains(t, names, ".env")
	require.Contains(t, names, "README.txt")
	var doc Document
	require.NoError(t, json.Unmarshal(names["secrets.json"], &doc))
	assert.Len(t, doc.Secrets, 6, "every type, in the JSON")
	assert.Equal(t, "pw", doc.Secrets[4].Fields["password"])
}

func TestNewPassword(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		p, err := NewPassword()
		require.NoError(t, err)
		assert.Regexp(t, `^([a-km-zA-HJ-NP-Z2-9]{5}-){5}[a-km-zA-HJ-NP-Z2-9]{5}$`, p)
		assert.False(t, seen[p])
		seen[p] = true
	}
}

func TestFileNameAndKey(t *testing.T) {
	assert.Equal(t, "vaultly-production-db-2026-12-14.zip", FileName("Production / DB", "zip", exportedAt))
	assert.Equal(t, "vaultly-secret-2026-12-14.env", FileName("🔐", "env", exportedAt))
	assert.Equal(t, "exports/abc.zip", Key("abc", "zip"))
	assert.Equal(t, `attachment; filename=vaultly-x.zip`, ContentDisposition("vaultly-x.zip"))
}

func TestLocalStorage(t *testing.T) {
	dir := t.TempDir()
	s, err := NewLocalStorage(dir)
	require.NoError(t, err)
	ctx := t.Context()
	require.NoError(t, s.Put(ctx, "exports/one.zip", []byte("data")))
	info, err := os.Stat(filepath.Join(dir, "exports", "one.zip"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	f, err := s.Open("exports/one.zip")
	require.NoError(t, err)
	_ = f.Close()
	url, err := s.PresignedURL(ctx, "exports/one.zip", "x.zip", time.Hour)
	require.NoError(t, err)
	assert.Empty(t, url, "the API serves local files")

	require.NoError(t, s.Delete(ctx, "exports/one.zip"))
	require.NoError(t, s.Delete(ctx, "exports/one.zip"), "deleting twice is fine")
	_, err = s.Open("exports/one.zip")
	require.Error(t, err)

	for _, bad := range []string{"../x", "exports/../../etc/passwd", "exports/a/b", "other/x.zip", "exports/", `exports/a\b`} {
		require.ErrorIs(t, s.Put(ctx, bad, nil), ErrBadKey, bad)
		_, err = s.Open(bad)
		require.ErrorIs(t, err, ErrBadKey, bad)
	}
}
