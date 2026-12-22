package backup

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const passphrase = "correct horse battery staple"

// quick is passphrase without the second age spends on hashing it.
func quick(t *testing.T) []age.Recipient {
	t.Helper()
	r, err := age.NewScryptRecipient(passphrase)
	require.NoError(t, err)
	r.SetWorkFactor(4)
	return []age.Recipient{r}
}

func sample(t *testing.T, to []age.Recipient, rows []byte, end Totals) []byte {
	t.Helper()
	var out bytes.Buffer
	a, err := newArchiveWriter(&out, to, time.Unix(1_800_000_000, 0))
	require.NoError(t, err)
	require.NoError(t, a.json(manifestName, Manifest{Format: format, Schema: 49, MasterKeys: []int{1}}))
	p := &partWriter{a: a, name: "users"}
	for chunk := range slices.Chunk(rows, 1000) {
		_, err = p.Write(chunk)
		require.NoError(t, err)
	}
	require.NoError(t, p.Close())
	require.NoError(t, a.file(filePrefix+"exports/x.zip", 3, strings.NewReader("zip")))
	require.NoError(t, a.json(endName, end))
	require.NoError(t, a.Close())
	return out.Bytes()
}

// A table longer than one part reads back as it was, and the file after it.
func TestArchive_RoundTrip(t *testing.T) {
	rows := bytes.Repeat([]byte("0123456789abcdef\n"), partSize/8)
	data := sample(t, quick(t), rows, Totals{Rows: map[string]int64{"users": 9}, Files: 1})
	assert.NotContains(t, string(data), "users")

	ids, err := Identities(passphrase, "")
	require.NoError(t, err)
	a, m, err := openArchive(bytes.NewReader(data), ids)
	require.NoError(t, err)
	assert.Equal(t, uint(49), m.Schema)
	name, ok := a.atTable()
	require.True(t, ok)
	assert.Equal(t, "users", name)
	got, err := io.ReadAll(a.table("users"))
	require.NoError(t, err)
	assert.True(t, bytes.Equal(rows, got))
	key, ok := a.atFile()
	require.True(t, ok)
	assert.Equal(t, "exports/x.zip", key)
	require.NoError(t, a.next())
	end, err := a.finish()
	require.NoError(t, err)
	assert.Equal(t, int64(9), end.AllRows())
}

// However a file is damaged, reading it is an error.
func TestInspect_Damaged(t *testing.T) {
	good := sample(t, quick(t), []byte("row\n"), Totals{Files: 1})
	ids, err := Identities(passphrase, "")
	require.NoError(t, err)
	_, _, err = Inspect(bytes.NewReader(good), ids)
	require.NoError(t, err)

	for _, cut := range []int{0, 10, len(good) / 2, len(good) - 1} {
		_, _, err = Inspect(bytes.NewReader(good[:cut]), ids)
		require.ErrorIs(t, err, ErrDamaged, "cut at %d of %d", cut, len(good))
	}
	flipped := bytes.Clone(good)
	flipped[len(flipped)-20] ^= 1
	_, _, err = Inspect(bytes.NewReader(flipped), ids)
	require.ErrorIs(t, err, ErrDamaged)
	_, _, err = Inspect(bytes.NewReader(sample(t, quick(t), []byte("row\n"), Totals{Files: 2})), ids)
	require.ErrorIs(t, err, ErrDamaged, "a file is missing")

	other, err := Identities("another passphrase, long enough", "")
	require.NoError(t, err)
	_, _, err = Inspect(bytes.NewReader(good), other)
	require.ErrorIs(t, err, ErrWrongKey)
}

// Damage after the last entry is noticed too: nothing is taken on trust
// because the rows were already read.
func TestInspect_DamagedTail(t *testing.T) {
	good := sample(t, quick(t), nil, Totals{Files: 1})
	ids, err := Identities(passphrase, "")
	require.NoError(t, err)
	bad := bytes.Clone(good)
	bad[len(bad)-1] ^= 1
	_, _, err = Inspect(bytes.NewReader(bad), ids)
	require.ErrorIs(t, err, ErrDamaged)
}

func TestInspect_UnknownFormat(t *testing.T) {
	var out bytes.Buffer
	a, err := newArchiveWriter(&out, quick(t), time.Now())
	require.NoError(t, err)
	require.NoError(t, a.json(manifestName, Manifest{Format: format + 1, Release: "9.0.0"}))
	require.NoError(t, a.Close())
	ids, err := Identities(passphrase, "")
	require.NoError(t, err)
	_, _, err = Inspect(&out, ids)
	require.ErrorIs(t, err, ErrFormat)
	assert.Contains(t, err.Error(), "9.0.0")
}

func TestKeys_Pair(t *testing.T) {
	pair, err := age.GenerateHybridIdentity()
	require.NoError(t, err)
	second, err := age.GenerateHybridIdentity()
	require.NoError(t, err)
	to, err := Recipients("", pair.Recipient().String()+", "+second.Recipient().String())
	require.NoError(t, err)
	data := sample(t, to, nil, Totals{Files: 1})
	for _, id := range []*age.HybridIdentity{pair, second} {
		// A passphrase set for other backups doesn't get in the way.
		ids, err := Identities(passphrase, id.String())
		require.NoError(t, err)
		_, _, err = Inspect(bytes.NewReader(data), ids)
		require.NoError(t, err)
	}
}

func TestKeys_Refused(t *testing.T) {
	const masterKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	for name, tc := range map[string]struct {
		passphrase, public string
		want               error
	}{
		"nothing":          {"", "", ErrNoKey},
		"both":             {passphrase, "age1x", ErrTwoKeys},
		"short":            {"short", "", ErrWeakPassphrase},
		"the master key":   {strings.ToUpper(masterKey), "", ErrReusedSecret},
		"a DB password":    {"database-password-1", "", ErrReusedSecret},
		"not a public key": {"", "ssh-ed25519 AAAA", nil},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Recipients(tc.passphrase, tc.public, "", masterKey, "database-password-1")
			require.Error(t, err)
			if tc.want != nil {
				assert.ErrorIs(t, err, tc.want)
			}
		})
	}
	_, err := Identities("", "")
	require.ErrorIs(t, err, ErrNoKey)
	_, err = Identities("", "AGE-SECRET-KEY-1TYPO")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "TYPO", "a private key isn't printed back")
}
