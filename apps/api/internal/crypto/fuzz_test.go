package crypto

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The fuzz tests (Slice 12.4, ADR-084) run their seeds with every `go test`;
// .github/scripts/fuzz.sh makes up more.

func fuzzRing(tb testing.TB) *KeyRing {
	tb.Helper()
	r, err := NewKeyRing(map[KeyID][]byte{LegacyKeyID: testKey(1), 2: testKey(2)}, 2)
	require.NoError(tb, err)
	return r
}

// What's sealed opens to the same bytes, and to nothing once a bit of it or
// of what it's bound to is different.
func FuzzKeyRing_Seal(f *testing.F) {
	f.Add([]byte("hunter2"), []byte("vaultly/secret/v2:a:b"), uint(0))
	f.Add([]byte{}, []byte{}, uint(12*8))
	ring := fuzzRing(f)
	f.Fuzz(func(t *testing.T, plaintext, aad []byte, bit uint) {
		sealed, err := ring.Seal(plaintext, aad)
		require.NoError(t, err)
		got, err := ring.Open(sealed, aad)
		require.NoError(t, err)
		require.Equal(t, string(plaintext), string(got))

		_, err = ring.Open(sealed, append([]byte("x"), aad...))
		require.ErrorIs(t, err, ErrDecrypt)

		id, body := SplitKeyID(sealed)
		require.Equal(t, KeyID(2), id)
		raw, err := base64.StdEncoding.DecodeString(body)
		require.NoError(t, err)
		bit %= uint(len(raw)) * 8
		raw[bit/8] ^= 1 << (bit % 8)
		_, err = ring.Open(Prefix(id)+base64.StdEncoding.EncodeToString(raw), aad)
		require.ErrorIs(t, err, ErrDecrypt)
	})
}

// Nothing that wasn't sealed with a key of the ring opens, whatever its
// shape.
func FuzzKeyRing_Open(f *testing.F) {
	ring := fuzzRing(f)
	for _, s := range []string{"", "k", "k1:", "k2:AAAA", "k02:AAAA", "k999999999999999999999:", "k1:k2:", strings.Repeat("A", 40)} {
		f.Add(s, []byte("aad"))
	}
	f.Fuzz(func(t *testing.T, encoded string, aad []byte) {
		id, body := SplitKeyID(encoded)
		if id != 0 && body != encoded {
			require.Equal(t, encoded, Prefix(id)+body, "an id is written one way only")
		}
		_, err := ring.Open(encoded, aad)
		if id == LegacyKeyID || id == 2 {
			require.ErrorIs(t, err, ErrDecrypt)
		} else {
			require.ErrorIs(t, err, ErrUnknownKey)
		}
	})
}

// The settings give a ring that seals with the key they name, or an error
// that doesn't repeat a key.
func FuzzParseKeyRing(f *testing.F) {
	f.Add(hexKey(1), "", 0)
	f.Add("", "1:"+hexKey(1)+", 2:"+hexKey(2), 2)
	f.Add(hexKey(1), "1:"+hexKey(2), 1)
	f.Add("", "300:"+hexKey(1), 300)
	f.Fuzz(func(t *testing.T, single, multi string, active int) {
		ring, err := ParseKeyRing(single, multi, active)
		if err != nil {
			for _, key := range append(strings.FieldsFunc(multi, func(r rune) bool { return r == ',' || r == ':' }), single) {
				if len(key) >= KeySize {
					require.NotContains(t, err.Error(), key)
				}
			}
			return
		}
		if active != 0 {
			require.Equal(t, KeyID(active), ring.Active())
		}
		require.Contains(t, ring.IDs(), ring.Active())
		sealed, err := ring.Seal([]byte("v"), nil)
		require.NoError(t, err)
		got, err := ring.Open(sealed, nil)
		require.NoError(t, err)
		require.Equal(t, "v", string(got))
	})
}
