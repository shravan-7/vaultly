package export

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

// An export opens with its password to what was put in it, and with no
// other.
func FuzzEncryptedZip(f *testing.F) {
	f.Add("correct-horse", "Production", "Stripe", "sk_live_1")
	f.Add("", "\n", "\u2028", "\x00")
	f.Fuzz(func(t *testing.T, password, vault, label, value string) {
		if !utf8.ValidString(vault) || !utf8.ValidString(label) || !utf8.ValidString(value) {
			t.Skip("no vault has this")
		}
		doc := &Document{Format: "vaultly-export/v1", Vault: vault, Secrets: []Secret{{
			Label: label, Type: typeAPIKey, Tags: []string{}, Fields: map[string]string{"key": value},
			CustomFields: []CustomField{{Name: label, Value: value, Hidden: true}},
		}}}
		entries, err := BuildZipEntries(doc)
		require.NoError(t, err)
		var out bytes.Buffer
		require.NoError(t, WriteEncryptedZip(&out, password, entries, time.Unix(1_800_000_000, 0)))

		files, err := ReadEncryptedZip(out.Bytes(), password)
		require.NoError(t, err)
		require.Len(t, files, len(entries))
		for i := range entries {
			require.True(t, bytes.Equal(entries[i].Data, files[entries[i].Name]), entries[i].Name)
		}
		var got Document
		require.NoError(t, json.Unmarshal(files["secrets.json"], &got))
		require.Equal(t, doc, &got)

		_, err = ReadEncryptedZip(out.Bytes(), password+"x")
		require.ErrorIs(t, err, ErrWrongPassword)
	})
}

// A file that isn't an export is an error, not a crash.
func FuzzReadEncryptedZip(f *testing.F) {
	var out bytes.Buffer
	require.NoError(f, WriteEncryptedZip(&out, "pw", []ZipEntry{{Name: "a", Data: []byte("b")}}, time.Unix(1_800_000_000, 0)))
	f.Add(out.Bytes())
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if files, err := ReadEncryptedZip(data, "pw"); err != nil {
			require.Nil(t, files)
		}
	})
}
