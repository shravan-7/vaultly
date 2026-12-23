package crypto_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
)

func newCipher(t *testing.T) *crypto.Cipher {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	c, err := crypto.NewCipher(key)
	require.NoError(t, err)
	return c
}

func TestSealOpen_RoundTrip(t *testing.T) {
	c := newCipher(t)
	plaintext := []byte(`{"password":"s3cr3t","url":"https://example.com"}`)
	aad := []byte("secret:1")

	sealed, err := c.Seal(plaintext, aad)
	require.NoError(t, err)
	assert.NotContains(t, sealed, "s3cr3t")

	raw, err := base64.StdEncoding.DecodeString(sealed)
	require.NoError(t, err)
	assert.Len(t, raw, 12+len(plaintext)+16, "nonce || ciphertext || 16-byte tag")

	opened, err := c.Open(sealed, aad)
	require.NoError(t, err)
	assert.Equal(t, plaintext, opened)
}

// A fresh nonce per call: sealing the same value twice never yields the same
// ciphertext (nonce reuse would break GCM entirely).
func TestSeal_FreshNoncePerCall(t *testing.T) {
	c := newCipher(t)
	seen := map[string]bool{}
	nonces := map[string]bool{}
	for range 200 {
		sealed, err := c.Seal([]byte("same"), nil)
		require.NoError(t, err)
		require.False(t, seen[sealed], "ciphertext repeated")
		seen[sealed] = true
		raw, _ := base64.StdEncoding.DecodeString(sealed)
		require.False(t, nonces[string(raw[:12])], "nonce repeated")
		nonces[string(raw[:12])] = true
	}
}

func TestOpen_RejectsTamperingAndMisuse(t *testing.T) {
	c := newCipher(t)
	aad := []byte("secret:1")
	sealed, err := c.Seal([]byte("value"), aad)
	require.NoError(t, err)
	raw, _ := base64.StdEncoding.DecodeString(sealed)

	flip := func(i int) string {
		b := bytes.Clone(raw)
		b[i] ^= 0x01
		return base64.StdEncoding.EncodeToString(b)
	}
	cases := map[string]struct {
		value string
		aad   []byte
		c     *crypto.Cipher
	}{
		"flipped nonce bit":      {flip(0), aad, c},
		"flipped ciphertext bit": {flip(13), aad, c},
		"flipped tag bit":        {flip(len(raw) - 1), aad, c},
		"truncated":              {base64.StdEncoding.EncodeToString(raw[:20]), aad, c},
		"empty":                  {"", aad, c},
		"not base64":             {"%%%", aad, c},
		"other secret's binding": {sealed, []byte("secret:2"), c},
		"no binding":             {sealed, nil, c},
		"other key":              {sealed, aad, newCipher(t)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := tc.c.Open(tc.value, tc.aad)
			require.ErrorIs(t, err, crypto.ErrDecrypt)
		})
	}
}

func TestParseKey(t *testing.T) {
	good := strings.Repeat("ab", 32)
	key, err := crypto.ParseKey(good)
	require.NoError(t, err)
	assert.Len(t, key, 32)

	for _, bad := range []string{
		"",
		strings.Repeat("ab", 31),
		strings.Repeat("ab", 33),
		strings.Repeat("zz", 32),
		base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)), // the old CI format
	} {
		_, parseErr := crypto.ParseKey(bad)
		require.ErrorIsf(t, parseErr, crypto.ErrInvalidKey, "key %q", bad)
	}

	_, err = crypto.NewCipher(make([]byte, 16))
	require.ErrorIs(t, err, crypto.ErrInvalidKey, "AES-128 keys are refused")

	key, err = crypto.ParseKey(hex.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	require.NoError(t, err)
	c, err := crypto.NewCipher(key)
	require.NoError(t, err)
	sealed, err := c.Seal([]byte("x"), nil)
	require.NoError(t, err)
	_, err = c.Open(sealed, nil)
	require.NoError(t, err)
}
