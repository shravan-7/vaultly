package keyprovider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// memory is a provider whose key is in this process.
type memory struct {
	cipher  *crypto.Cipher
	opens   int
	corrupt bool
}

func newMemory(t *testing.T) *memory {
	t.Helper()
	c, err := crypto.NewCipher(bytes.Repeat([]byte{9}, crypto.KeySize))
	require.NoError(t, err)
	return &memory{cipher: c}
}

func (m *memory) Seal(_ context.Context, name string, key []byte, id crypto.KeyID) (sealed []byte, canonical string, err error) {
	s, err := m.cipher.Seal(key, []byte(name+binding(id)))
	return []byte(s), name, err
}

func (m *memory) Open(_ context.Context, name string, sealed []byte, id crypto.KeyID) ([]byte, error) {
	m.opens++
	key, err := m.cipher.Open(string(sealed), []byte(name+binding(id)))
	if m.corrupt && err == nil {
		key[0] ^= 1
	}
	return key, err
}

func only(p Provider) Providers {
	return func(context.Context, string) (Provider, error) { return p, nil }
}

const testARN = "arn:aws:kms:eu-west-1:111122223333:key/0b6f2c1e-3d8a-4f5b-9c7d-1e2f3a4b5c6d"

func TestSealedKey_OpensToARingThatSealsAndOpens(t *testing.T) {
	p := newMemory(t)
	entry, err := NewSealedKey(t.Context(), only(p), 2, AWSKMS, testARN)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(entry, "2:awskms:"+testARN+":"))

	plain := strings.Repeat("ab", crypto.KeySize)
	opened, err := OpenAll(t.Context(), only(p), " 3:"+plain+" , "+entry+" ")
	require.NoError(t, err)
	assert.Contains(t, opened, "3:"+plain, "a plain entry stays")
	assert.NotContains(t, opened, "awskms")
	ring, err := crypto.ParseKeyRing("", opened, 2)
	require.NoError(t, err)
	assert.Equal(t, []crypto.KeyID{2, 3}, ring.IDs())
	sealed, err := ring.Seal([]byte("hello"), nil)
	require.NoError(t, err)

	// Another start opens the same key.
	opened, err = OpenAll(t.Context(), only(p), entry)
	require.NoError(t, err)
	again, err := crypto.ParseKeyRing("", opened, 2)
	require.NoError(t, err)
	got, err := again.Open(sealed, nil)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(got))
}

func TestNewSealedKey_RefusesAKeyItCantOpenAgain(t *testing.T) {
	p := newMemory(t)
	p.corrupt = true
	_, err := NewSealedKey(t.Context(), only(p), 2, AWSKMS, testARN)
	require.ErrorIs(t, err, ErrProvider)
}

// An entry copied to another id doesn't open: the id is authenticated.
func TestOpenAll_AnEntryBelongsToItsID(t *testing.T) {
	p := newMemory(t)
	entry, err := NewSealedKey(t.Context(), only(p), 2, AWSKMS, testARN)
	require.NoError(t, err)
	_, err = OpenAll(t.Context(), only(p), "3"+strings.TrimPrefix(entry, "2"))
	require.ErrorIs(t, err, crypto.ErrDecrypt)
}

func TestOpenAll_AsksNoProviderWithoutASealedEntry(t *testing.T) {
	none := func(context.Context, string) (Provider, error) { return nil, errors.New("asked") }
	for _, multi := range []string{"", "2:" + strings.Repeat("ab", 32), "garbage", "2:x,,3:y"} {
		opened, err := OpenAll(t.Context(), none, multi)
		require.NoError(t, err)
		assert.Equal(t, multi, opened)
	}
}

// Malformed entries fail, naming the id and never the content.
func TestOpenAll_RefusesMalformedEntries(t *testing.T) {
	secret := hex.EncodeToString(bytes.Repeat([]byte{0xAB}, 32))
	blob := base64.StdEncoding.EncodeToString([]byte("sealed"))
	for name, entry := range map[string]string{
		"no id":             "x:awskms:name:" + blob,
		"unknown provider":  "2:azure:name:" + blob,
		"a key for a name":  "2:" + secret + ":" + secret,
		"no name":           "2:awskms:" + blob,
		"an empty name":     "2:awskms::" + blob,
		"not base64":        "2:awskms:name:" + secret + "!",
		"an empty blob":     "2:awskms:name:",
		"an id over uint16": "70000:awskms:name:" + blob,
	} {
		_, err := OpenAll(t.Context(), only(newMemory(t)), entry)
		require.ErrorIsf(t, err, ErrEntry, "%s", name)
		assert.NotContains(t, err.Error(), secret, name)
	}
	short := &fixed{key: []byte("short")}
	_, err := OpenAll(t.Context(), only(short), "2:awskms:name:"+blob)
	require.ErrorIs(t, err, ErrEntry)
}

type fixed struct{ key []byte }

func (f *fixed) Seal(context.Context, string, []byte, crypto.KeyID) (sealed []byte, canonical string, err error) {
	return nil, "", errors.New("not used")
}

func (f *fixed) Open(context.Context, string, []byte, crypto.KeyID) ([]byte, error) {
	return f.key, nil
}

func TestFromEnv_UnknownProvider(t *testing.T) {
	_, err := FromEnv()(t.Context(), "azure")
	require.ErrorIs(t, err, ErrEntry)
}
