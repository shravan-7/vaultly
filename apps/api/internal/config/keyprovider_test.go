package config

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Load opens the keys a provider sealed, so the API and worker get them.
func TestLoad_OpensSealedKeys(t *testing.T) {
	key := strings.Repeat("k", 32)
	vault := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/transit/decrypt/vaultly", r.URL.Path)
		assert.Equal(t, "token", r.Header.Get("X-Vault-Token"))
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"plaintext": base64.StdEncoding.EncodeToString([]byte(key))}})
	}))
	t.Cleanup(vault.Close)
	for k, v := range map[string]string{
		"APP_ENV": testEnv, "DATABASE_URL": "postgres://x", "REDIS_URL": "redis://x", "JWT_PRIVATE_KEY": "x", "JWT_PUBLIC_KEY": "x",
		"APP_CORS_ORIGINS": "http://localhost:3000",
		"VAULT_MASTER_KEY": "", "VAULT_MASTER_KEYS": "2:vault:transit/vaultly:" + base64.StdEncoding.EncodeToString([]byte("sealed")), "VAULT_MASTER_KEY_ID": "2",
		"VAULT_ADDR": vault.URL, "VAULT_TOKEN": "token\n",
	} {
		t.Setenv(k, v)
	}
	cfg, err := Load()
	require.NoError(t, err)
	ring, err := cfg.MasterKeyRing()
	require.NoError(t, err)
	assert.EqualValues(t, 2, ring.Active())
}
