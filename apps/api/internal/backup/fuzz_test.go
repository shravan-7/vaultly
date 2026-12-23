package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/require"
)

// seal compresses and encrypts data as an archive's tar would be.
func seal(tb testing.TB, to age.Recipient, data []byte) []byte {
	tb.Helper()
	var out bytes.Buffer
	enc, err := age.Encrypt(&out, to)
	require.NoError(tb, err)
	gz := gzip.NewWriter(enc)
	_, err = gz.Write(data)
	require.NoError(tb, err)
	require.NoError(tb, gz.Close())
	require.NoError(tb, enc.Close())
	return out.Bytes()
}

// A backup whose contents aren't what Vaultly writes, though they were
// encrypted for the right key, is refused with one of the package's errors.
func FuzzInspect(f *testing.F) {
	id, err := age.GenerateHybridIdentity()
	require.NoError(f, err)

	good := func(entries ...[2]string) []byte {
		var out bytes.Buffer
		w := tar.NewWriter(&out)
		for i := range entries {
			e := &entries[i]
			require.NoError(f, w.WriteHeader(&tar.Header{Name: e[0], Size: int64(len(e[1])), Mode: 0o600}))
			_, err := w.Write([]byte(e[1]))
			require.NoError(f, err)
		}
		require.NoError(f, w.Close())
		return out.Bytes()
	}
	manifest := [2]string{manifestName, `{"format":1,"schema":49}`}
	f.Add(good(manifest, [2]string{"tables/users/000001", "row\n"}, [2]string{"files/x", "zip"}, [2]string{endName, `{"files":1}`}))
	f.Add(good(manifest, [2]string{endName, `{"files":-1}`}))
	f.Add(good([2]string{manifestName, `{"format":2}`}))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		file := seal(t, id.Recipient(), data)
		m, _, err := Inspect(bytes.NewReader(file), []age.Identity{id})
		if err != nil {
			require.True(t, errors.Is(err, ErrDamaged) || errors.Is(err, ErrFormat), "%v", err)
			return
		}
		require.Equal(t, format, m.Format)

		// Every table reads to its end, as a restore reads it.
		a, _, err := openArchive(bytes.NewReader(file), []age.Identity{id})
		require.NoError(t, err)
		for {
			name, ok := a.atTable()
			if !ok {
				break
			}
			_, err = io.Copy(io.Discard, a.table(name))
			require.NoError(t, err)
		}
	})
}
