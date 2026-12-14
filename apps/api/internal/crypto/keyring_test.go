package crypto

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, KeySize) }

func hexKey(b byte) string { return hex.EncodeToString(testKey(b)) }

func TestKeyRing_SealsWithTheActiveKeyAndOpensAny(t *testing.T) {
	aad := []byte("aad")
	old, err := NewKeyRing(map[KeyID][]byte{1: testKey(1)}, 1)
	require.NoError(t, err)
	sealedOld, err := old.Seal([]byte("hello"), aad)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(sealedOld, "k1:"))

	ring, err := NewKeyRing(map[KeyID][]byte{1: testKey(1), 2: testKey(2)}, 2)
	require.NoError(t, err)
	sealedNew, err := ring.Seal([]byte("hello"), aad)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(sealedNew, "k2:"))

	for _, v := range []string{sealedOld, sealedNew} {
		got, err := ring.Open(v, aad)
		require.NoError(t, err)
		assert.Equal(t, "hello", string(got))
	}
	assert.Equal(t, []KeyID{1, 2}, ring.IDs())
}

// A value from before key ids (a bare Cipher's output) is key 1's.
func TestKeyRing_OpensLegacyValuesAsKey1(t *testing.T) {
	c, err := NewCipher(testKey(1))
	require.NoError(t, err)
	var legacy string
	// Make sure a legacy value starting with 'k' is handled too.
	for i := 0; i < 2000 && !strings.HasPrefix(legacy, "k"); i++ {
		legacy, err = c.Seal([]byte("legacy"), nil)
		require.NoError(t, err)
	}
	require.True(t, strings.HasPrefix(legacy, "k"))
	id, body := SplitKeyID(legacy)
	assert.Equal(t, LegacyKeyID, id)
	assert.Equal(t, legacy, body)

	ring, err := NewKeyRing(map[KeyID][]byte{1: testKey(1), 2: testKey(2)}, 2)
	require.NoError(t, err)
	got, err := ring.Open(legacy, nil)
	require.NoError(t, err)
	assert.Equal(t, "legacy", string(got))
}

// Decryption fails closed: a missing key is an error, never another key.
func TestKeyRing_MissingKeyFailsClosed(t *testing.T) {
	both, err := NewKeyRing(map[KeyID][]byte{1: testKey(1), 2: testKey(2)}, 1)
	require.NoError(t, err)
	sealed, err := both.Seal([]byte("x"), nil)
	require.NoError(t, err)

	onlyTwo, err := NewKeyRing(map[KeyID][]byte{2: testKey(2)}, 2)
	require.NoError(t, err)
	_, err = onlyTwo.Open(sealed, nil)
	require.ErrorIs(t, err, ErrUnknownKey)

	// Relabelled to name key 2: the key is there, but the value isn't its.
	_, err = onlyTwo.Open("k2:"+strings.TrimPrefix(sealed, "k1:"), nil)
	require.ErrorIs(t, err, ErrDecrypt)

	for _, bad := range []string{"k0:abc", "k01:abc", "k99999:abc", "kx:abc"} {
		_, err = onlyTwo.Open(bad, nil)
		require.ErrorIs(t, err, ErrUnknownKey, bad)
	}
}

func TestKeyRing_Reseal(t *testing.T) {
	aad := []byte("bound")
	old, err := NewKeyRing(map[KeyID][]byte{1: testKey(1)}, 1)
	require.NoError(t, err)
	sealed, err := old.Seal([]byte("value"), aad)
	require.NoError(t, err)

	ring, err := NewKeyRing(map[KeyID][]byte{1: testKey(1), 2: testKey(2)}, 2)
	require.NoError(t, err)
	resealed, changed, err := ring.Reseal(sealed, aad)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.True(t, strings.HasPrefix(resealed, "k2:"))

	again, changed, err := ring.Reseal(resealed, aad)
	require.NoError(t, err)
	assert.False(t, changed, "already on the active key")
	assert.Equal(t, resealed, again)

	_, err = ring.Open(resealed, []byte("other"))
	require.ErrorIs(t, err, ErrDecrypt, "still bound to its associated data")
	_, _, err = ring.Reseal(sealed, []byte("other"))
	require.ErrorIs(t, err, ErrDecrypt)
}

func TestParseKeyRing(t *testing.T) {
	k1, k2, k3 := hexKey(1), hexKey(2), hexKey(3)
	ok := []struct {
		name          string
		single, multi string
		active        int
		want          KeyID
		ids           []KeyID
	}{
		{"VAULT_MASTER_KEY alone is key 1", k1, "", 0, 1, []KeyID{1}},
		{"VAULT_MASTER_KEY with its id", k1, "", 1, 1, []KeyID{1}},
		{"a list", "", "1:" + k1 + ", 2:" + k2, 2, 2, []KeyID{1, 2}},
		{"VAULT_MASTER_KEY plus new keys", k1, "2:" + k2 + ",3:" + k3, 3, 3, []KeyID{1, 2, 3}},
		{"key 1 repeated identically", k1, "1:" + k1 + ",2:" + k2, 1, 1, []KeyID{1, 2}},
	}
	for _, tc := range ok {
		ring, err := ParseKeyRing(tc.single, tc.multi, tc.active)
		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.want, ring.Active(), tc.name)
		assert.Equal(t, tc.ids, ring.IDs(), tc.name)
	}

	bad := []struct {
		name          string
		single, multi string
		active        int
	}{
		{"nothing", "", "", 0},
		{"a list without an active id", "", "1:" + k1, 0},
		{"an active id not in the ring", k1, "", 2},
		{"an id out of range", "", "0:" + k1, 0},
		{"a malformed entry", "", k1, 1},
		{"a short key", "", "1:abcd", 1},
		{"an id twice", "", "1:" + k1 + ",1:" + k2, 1},
		{"key 1 contradicting VAULT_MASTER_KEY", k1, "1:" + k2, 1},
		{"one key under two ids", "", "1:" + k1 + ",2:" + k1, 1},
		{"a negative active id", k1, "", -1},
	}
	for _, tc := range bad {
		_, err := ParseKeyRing(tc.single, tc.multi, tc.active)
		require.Error(t, err, tc.name)
		for _, k := range []string{k1, k2} {
			assert.NotContains(t, err.Error(), k, "%s: the error never echoes a key", tc.name)
		}
	}
}

func TestKeyRing_DeriveKey(t *testing.T) {
	one, err := NewKeyRing(map[KeyID][]byte{1: testKey(1), 2: testKey(2)}, 1)
	require.NoError(t, err)
	two, err := NewKeyRing(map[KeyID][]byte{1: testKey(1), 2: testKey(2)}, 2)
	require.NoError(t, err)
	a, err := one.DeriveKey("vaultly/test/v1")
	require.NoError(t, err)
	assert.Len(t, a, KeySize)
	again, err := one.DeriveKey("vaultly/test/v1")
	require.NoError(t, err)
	assert.Equal(t, a, again, "deterministic")
	other, err := one.DeriveKey("vaultly/other/v1")
	require.NoError(t, err)
	assert.NotEqual(t, a, other, "one key per purpose")
	rotated, err := two.DeriveKey("vaultly/test/v1")
	require.NoError(t, err)
	assert.NotEqual(t, a, rotated, "follows the active key")
	assert.NotEqual(t, testKey(1), a, "never the master key itself")
}
