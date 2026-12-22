package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// rotate-keys, backup and restore open the keys a provider sealed.
func TestRingFromEnv_OpensSealedKeys(t *testing.T) {
	vault := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"plaintext":"` + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))) + `"}}`))
	}))
	t.Cleanup(vault.Close)
	t.Setenv("VAULT_ADDR", vault.URL)
	t.Setenv("VAULT_TOKEN", "token")
	t.Setenv("VAULT_MASTER_KEY", "")
	t.Setenv("VAULT_MASTER_KEYS", "2:vault:transit/vaultly:"+base64.StdEncoding.EncodeToString([]byte("sealed")))
	t.Setenv("VAULT_MASTER_KEY_ID", "2")
	_, err := ringFromEnv(t.Context())
	require.NoError(t, err)
}
