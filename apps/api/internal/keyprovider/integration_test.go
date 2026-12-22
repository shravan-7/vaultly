//go:build integration

package keyprovider

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func start(t *testing.T, image, port string, ready wait.Strategy, opts ...testcontainers.ContainerCustomizer) string {
	t.Helper()
	c, err := testcontainers.Run(t.Context(), image, append(opts,
		testcontainers.WithExposedPorts(port), testcontainers.WithWaitStrategy(ready))...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	endpoint, err := c.PortEndpoint(t.Context(), port, "http")
	require.NoError(t, err)
	return endpoint
}

// checkProvider makes a key and opens it, and moves its entry to another id.
func checkProvider(t *testing.T, provider, name string) (entry string) {
	t.Helper()
	entry, err := NewSealedKey(t.Context(), FromEnv(), 2, provider, name)
	require.NoError(t, err)
	opened, err := OpenAll(t.Context(), FromEnv(), entry)
	require.NoError(t, err)
	assert.Regexp(t, `^2:[0-9a-f]{64}$`, opened)
	_, err = OpenAll(t.Context(), FromEnv(), "3"+strings.TrimPrefix(entry, "2"))
	require.ErrorIs(t, err, ErrProvider, "an entry belongs to its id")
	return entry
}

// A real Vault, with a token that may use one key and do nothing else.
func TestVaultTransit_RealServer(t *testing.T) {
	t.Parallel()
	addr := start(t, "hashicorp/vault:1.21", "8200/tcp", wait.ForHTTP("/v1/sys/health").WithPort("8200/tcp").WithStartupTimeout(time.Minute),
		testcontainers.WithEnv(map[string]string{"VAULT_DEV_ROOT_TOKEN_ID": "root", "SKIP_SETCAP": "true"}))
	root := func(path string, in, out any) {
		t.Helper()
		require.NoError(t, postJSON(t.Context(), newClient(nil), addr+"/v1/"+path, http.Header{"X-Vault-Token": {"root"}}, in, out))
	}
	// These answer 204, which postJSON takes for a refusal.
	setup := func(path, body string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, addr+"/v1/"+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("X-Vault-Token", "root")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		require.Less(t, resp.StatusCode, 300, path)
	}
	setup("sys/mounts/transit", `{"type":"transit"}`)
	setup("transit/keys/vaultly", `{}`)
	setup("transit/keys/other", `{}`)
	setup("sys/policies/acl/vaultly", `{"policy":"path \"transit/encrypt/vaultly\" { capabilities = [\"update\"] }\npath \"transit/decrypt/vaultly\" { capabilities = [\"update\"] }"}`)
	var out struct {
		Auth struct {
			ClientToken string `json:"client_token"` //nolint:tagliatelle // Vault's name
		} `json:"auth"`
	}
	root("auth/token/create", map[string]any{"policies": []string{"vaultly"}}, &out)

	providers := func(ctx context.Context, _ string) (Provider, error) {
		return newVault(ctx, env(map[string]string{"VAULT_ADDR": addr, "VAULT_TOKEN": out.Auth.ClientToken}))
	}
	entry, err := NewSealedKey(t.Context(), providers, 2, VaultTransit, "transit/vaultly")
	require.NoError(t, err, "encrypt and decrypt are all the token needs")
	first, err := OpenAll(t.Context(), providers, entry)
	require.NoError(t, err)
	_, err = OpenAll(t.Context(), providers, "3"+strings.TrimPrefix(entry, "2"))
	require.ErrorIs(t, err, ErrProvider, "an entry belongs to its id")
	_, err = NewSealedKey(t.Context(), providers, 2, VaultTransit, "transit/other")
	require.ErrorContains(t, err, "permission denied")

	// Rotating the key in Vault leaves the entry working.
	setup("transit/keys/vaultly/rotate", `{}`)
	again, err := OpenAll(t.Context(), providers, entry)
	require.NoError(t, err)
	assert.Equal(t, first, again)
}

// AWS's API as local-kms speaks it: the requests, the encryption context and
// the key's ARN. It checks neither signatures nor policies.
func TestAWSKMS_LocalServer(t *testing.T) {
	addr := start(t, "nsmithuk/local-kms@sha256:e070866476b20973a9e23a9b636204b7a222e4169a6e03198d27b80d47ed28e3", "8080/tcp", wait.ForListeningPort("8080/tcp").WithStartupTimeout(time.Minute))
	t.Setenv("AWS_ENDPOINT_URL_KMS", addr)
	t.Setenv("AWS_KMS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_KMS_SECRET_ACCESS_KEY", "test")
	a, err := newAWS(t.Context(), env(map[string]string{"AWS_KMS_ACCESS_KEY_ID": "test", "AWS_KMS_SECRET_ACCESS_KEY": "test"}))
	require.NoError(t, err)
	client := kms.NewFromConfig(a.cfg, func(o *kms.Options) { o.Region = "eu-west-2" })
	key, err := client.CreateKey(t.Context(), &kms.CreateKeyInput{})
	require.NoError(t, err)
	other, err := client.CreateKey(t.Context(), &kms.CreateKeyInput{})
	require.NoError(t, err)

	keyARN := aws.ToString(key.KeyMetadata.Arn)
	entry := checkProvider(t, AWSKMS, keyARN)
	assert.Contains(t, entry, keyARN)

	// Naming another key than the one that sealed it is refused.
	_, err = OpenAll(t.Context(), FromEnv(), strings.Replace(entry, keyARN, aws.ToString(other.KeyMetadata.Arn), 1))
	require.ErrorIs(t, err, ErrProvider)
}
