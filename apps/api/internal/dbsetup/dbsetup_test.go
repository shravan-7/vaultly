package dbsetup

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePassword(t *testing.T) {
	good := "a1B2c3D4e5F6g7H8-_.~"
	require.NoError(t, ValidatePassword(good, "owner-password-123"))
	require.ErrorIs(t, ValidatePassword("short", "x"), ErrWeakPassword)
	require.ErrorIs(t, ValidatePassword("0123456789abcdef@", "x"), ErrWeakPassword, "'@' would break the URL")
	require.ErrorIs(t, ValidatePassword("0123456789abcdéf", "x"), ErrWeakPassword, "ASCII only")
	require.ErrorIs(t, ValidatePassword(good, good), ErrSharedPassword)
}

func TestPgx5URL(t *testing.T) {
	assert.Equal(t, "pgx5://u:p@h:5432/d?sslmode=disable", pgx5URL("postgres://u:p@h:5432/d?sslmode=disable"))
	assert.Equal(t, "pgx5://u@h/d", pgx5URL("postgresql://u@h/d"))
}

// The verifier has Postgres's format and is a deterministic function of
// the password and salt. That Postgres accepts it is shown by the
// integration test, which logs in with the password.
func TestScramVerifier(t *testing.T) {
	salt := []byte("0123456789abcdef")
	v, err := ScramVerifier("correct-horse-battery", salt, 4096)
	require.NoError(t, err)

	head, keys, ok := strings.Cut(v, "$")
	require.True(t, ok)
	assert.Equal(t, "SCRAM-SHA-256", head)
	params, keyPair, ok := strings.Cut(keys, "$")
	require.True(t, ok)
	assert.Equal(t, "4096:"+base64.StdEncoding.EncodeToString(salt), params)
	stored, server, ok := strings.Cut(keyPair, ":")
	require.True(t, ok)
	for _, k := range []string{stored, server} {
		raw, decodeErr := base64.StdEncoding.DecodeString(k)
		require.NoError(t, decodeErr)
		assert.Len(t, raw, 32)
	}

	again, err := ScramVerifier("correct-horse-battery", salt, 4096)
	require.NoError(t, err)
	assert.Equal(t, v, again)
	other, err := ScramVerifier("correct-horse-battery!", salt, 4096)
	require.NoError(t, err)
	assert.NotEqual(t, v, other)
}
