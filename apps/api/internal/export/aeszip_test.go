package export

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // the format's MAC
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openAE2 reads an AE-2 entry back with the password: an independent check
// of the format, written from the spec.
func openAE2(t *testing.T, f *zip.File, password string) ([]byte, bool) {
	t.Helper()
	require.Equal(t, uint16(aesMethod), f.Method)
	require.Equal(t, uint16(flagEncrypted), f.Flags&flagEncrypted)
	require.Zero(t, f.CRC32, "AE-2 stores no CRC")
	r, err := f.OpenRaw()
	require.NoError(t, err)
	raw, err := io.ReadAll(r)
	require.NoError(t, err)
	salt, verifier := raw[:aesSaltLen], raw[aesSaltLen:aesSaltLen+aesVerifierLen]
	body := raw[aesSaltLen+aesVerifierLen : len(raw)-aesMACLen]
	tag := raw[len(raw)-aesMACLen:]
	encKey, macKey, wantVerifier, err := aesKeys(password, salt)
	require.NoError(t, err)
	if !bytes.Equal(verifier, wantVerifier) {
		return nil, false
	}
	mac := hmac.New(sha1.New, macKey)
	mac.Write(body)
	if !hmac.Equal(mac.Sum(nil)[:aesMACLen], tag) {
		return nil, false
	}
	deflated, err := aeCTR(encKey, body)
	require.NoError(t, err)
	plain, err := io.ReadAll(flate.NewReader(bytes.NewReader(deflated)))
	require.NoError(t, err)
	// The extra field names AE-2, AES-256 and deflate.
	require.GreaterOrEqual(t, len(f.Extra), 11)
	assert.Equal(t, uint16(aesExtraID), binary.LittleEndian.Uint16(f.Extra[0:2]))
	assert.Equal(t, []byte{'A', 'E', aesStrength256}, f.Extra[6:9])
	return plain, true
}

func sampleZip(t *testing.T, password string) []byte {
	t.Helper()
	big := strings.Repeat("STRIPE_KEY=sk_live_0123456789\n", 500) // several AES blocks, compressible
	var buf bytes.Buffer
	require.NoError(t, WriteEncryptedZip(&buf, password, []ZipEntry{
		{Name: "secrets.json", Data: []byte(`[{"label":"Stripe","fields":{"key":"sk_live_x"}}]`)},
		{Name: ".env", Data: []byte(big)},
		{Name: "empty.txt", Data: nil},
	}, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)))
	return buf.Bytes()
}

func TestWriteEncryptedZip_RoundTrip(t *testing.T) {
	const password = "correct-horse-battery-staple"
	data := sampleZip(t, password)
	assert.NotContains(t, string(data), "sk_live", "nothing readable in the archive")

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	require.Len(t, zr.File, 3)
	got, ok := openAE2(t, zr.File[0], password)
	require.True(t, ok)
	assert.JSONEq(t, `[{"label":"Stripe","fields":{"key":"sk_live_x"}}]`, string(got))
	got, ok = openAE2(t, zr.File[1], password)
	require.True(t, ok)
	assert.Equal(t, strings.Repeat("STRIPE_KEY=sk_live_0123456789\n", 500), string(got))
	got, ok = openAE2(t, zr.File[2], password)
	require.True(t, ok)
	assert.Empty(t, got)

	_, ok = openAE2(t, zr.File[0], "wrong password")
	assert.False(t, ok, "a wrong password doesn't open it")

	files, err := ReadEncryptedZip(data, password)
	require.NoError(t, err)
	assert.Len(t, files, 3)
	_, err = ReadEncryptedZip(data, "wrong password")
	require.ErrorIs(t, err, ErrWrongPassword)
}

// The archive opens in a real tool, when one is installed.
func TestWriteEncryptedZip_OpensIn7Zip(t *testing.T) {
	sevenZip, err := exec.LookPath("7z")
	if err != nil {
		t.Skip("7z not installed")
	}
	const password = "Tr0ub4dor-&3-but-longer"
	dir := t.TempDir()
	path := filepath.Join(dir, "export.zip")
	require.NoError(t, os.WriteFile(path, sampleZip(t, password), 0o600))

	args := []string{"x", "-y", "-p" + password, "-o" + filepath.Join(dir, "out"), path}
	out, err := exec.CommandContext(t.Context(), sevenZip, args...).CombinedOutput() //nolint:gosec // G204: the test's own 7z and temp paths
	require.NoErrorf(t, err, "7z: %s", out)
	env, err := os.ReadFile(filepath.Join(dir, "out", ".env")) //nolint:gosec // G304: the test's temp dir
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("STRIPE_KEY=sk_live_0123456789\n", 500), string(env))

	out, err = exec.CommandContext(t.Context(), sevenZip, "t", "-pwrong", path).CombinedOutput() //nolint:gosec // G204: as above
	require.Errorf(t, err, "7z must refuse a wrong password: %s", out)
}
