package service

import (
	"bytes"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
)

func fuzzCipher(tb testing.TB) SecretCipher {
	tb.Helper()
	ring, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{1: bytes.Repeat([]byte{7}, crypto.KeySize)}, 1)
	require.NoError(tb, err)
	return ring
}

var (
	fuzzSecret  = uuid.MustParse("6f3c1f0e-0000-4000-8000-000000000001")
	fuzzVersion = uuid.MustParse("6f3c1f0e-0000-4000-8000-000000000002")
)

// A version's values come back as they were sealed, custom fields too, and
// only as that version's.
func FuzzSecretBlob(f *testing.F) {
	f.Add("hunter2", "Recovery code", "123", true)
	f.Add("-----BEGIN-----\nx\n", `"$custom"`, "\x00\u2028<&>", false)
	c := fuzzCipher(f)
	f.Fuzz(func(t *testing.T, value, name, customValue string, hidden bool) {
		if !utf8.ValidString(value) || !utf8.ValidString(name) || !utf8.ValidString(customValue) {
			t.Skip("refused before sealing")
		}
		standard := SecretFields{"password": value}
		custom := []CustomField{{Name: name, Value: customValue, Hidden: hidden}}
		fields, err := withCustom(standard, custom)
		require.NoError(t, err)
		blob, err := sealSecretFields(c, fuzzSecret, fuzzVersion, fields)
		require.NoError(t, err)

		opened, err := openSecretFields(c, fuzzSecret, fuzzVersion, blob)
		require.NoError(t, err)
		gotStandard, gotCustom, err := SplitSecretFields(opened)
		require.NoError(t, err)
		require.Equal(t, standard, gotStandard)
		require.Equal(t, custom, gotCustom)

		_, err = openSecretFields(c, fuzzSecret, fuzzSecret, blob)
		require.ErrorIs(t, err, ErrSecretDecrypt, "another version")
		_, err = openSecretFields(c, fuzzVersion, fuzzVersion, blob)
		require.ErrorIs(t, err, ErrSecretDecrypt, "another secret")
	})
}

// A blob is read or refused whatever it holds: here as text that was never
// sealed, and as a sealed payload of any shape.
func FuzzOpenSecretFields(f *testing.F) {
	for _, s := range []string{`{"password":"x"}`, `{"$custom":"[{\"name\":\"a\"}]"}`, `{"$custom":"{"}`, `{"a":1}`, "null", "", "v2:k1:AAAA"} {
		f.Add([]byte(s))
	}
	c := fuzzCipher(f)
	f.Fuzz(func(t *testing.T, payload []byte) {
		_, err := openSecretFields(c, fuzzSecret, fuzzVersion, string(payload))
		require.ErrorIs(t, err, ErrSecretDecrypt)

		body, err := c.Seal(payload, secretAAD(fuzzSecret, fuzzVersion))
		require.NoError(t, err)
		_, err = openSecretFields(c, fuzzSecret, fuzzVersion, body)
		require.ErrorIs(t, err, ErrSecretDecrypt, "without the format's mark")
		fields, err := openSecretFields(c, fuzzSecret, fuzzVersion, sealedV2Prefix+body)
		if err != nil {
			require.ErrorIs(t, err, ErrSecretDecrypt)
			return
		}
		_, _, err = SplitSecretFields(fields)
		require.NoError(t, err)
	})
}
