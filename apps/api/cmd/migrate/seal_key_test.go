package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/keyprovider"
)

// echoProvider "seals" a key by reversing it, and remembers it.
type echoProvider struct{ key []byte }

func (p *echoProvider) Seal(_ context.Context, name string, key []byte, _ crypto.KeyID) (sealed []byte, canonical string, err error) {
	p.key = bytes.Clone(key)
	return []byte("sealed"), name + "-canonical", nil
}

func (p *echoProvider) Open(context.Context, string, []byte, crypto.KeyID) ([]byte, error) {
	return p.key, nil
}

func TestSealKey(t *testing.T) {
	t.Setenv("VAULT_MASTER_KEY", strings.Repeat("ab", 32))
	t.Setenv("VAULT_MASTER_KEYS", "2:"+strings.Repeat("cd", 32)+", 3:awskms:name:c2VhbGVk")
	p := &echoProvider{}
	providers := func(context.Context, string) (keyprovider.Provider, error) { return p, nil }

	var stdout, stderr bytes.Buffer
	require.NoError(t, runSealKey(t.Context(), []string{"-id", "4", "-provider", "vault", "-key", "transit/k"}, providers, &stdout, &stderr))
	assert.Equal(t, "4:vault:transit/k-canonical:c2VhbGVk\n", stdout.String(), "only the entry, so it can be redirected")
	assert.Contains(t, stderr.String(), "VAULT_MASTER_KEY_ID=4")

	for _, taken := range []string{"1", "2", "3"} {
		err := runSealKey(t.Context(), []string{"-id", taken, "-provider", "vault", "-key", "transit/k"}, providers, &stdout, &stderr)
		require.ErrorIs(t, err, errKeyIDInUse, taken)
	}
	for _, args := range [][]string{
		{},
		{"-id", "4"},
		{"-id", "0", "-provider", "vault", "-key", "k"},
		{"-id", "10000", "-provider", "vault", "-key", "k"},
		{"-id", "4", "-provider", "vault", "-key", "k", "extra"},
	} {
		require.ErrorIs(t, runSealKey(t.Context(), args, providers, &stdout, &stderr), errSealKeyUsage)
	}
	refuses := func(context.Context, string) (keyprovider.Provider, error) { return nil, errors.New("no") }
	stdout.Reset()
	require.Error(t, runSealKey(t.Context(), []string{"-id", "4", "-provider", "vault", "-key", "k"}, refuses, &stdout, &stderr))
	assert.Empty(t, stdout.String())
}
