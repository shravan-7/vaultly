package password_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/pkg/password"
)

func newHasher(t *testing.T) *password.Hasher {
	t.Helper()
	return password.NewHasher(password.DefaultParams())
}

func TestHasher_Hash_ProducesArgon2idEncoding(t *testing.T) {
	h := newHasher(t)

	hash, err := h.Hash("Password123!")
	require.NoError(t, err)

	// PHC-style Argon2id encoding, with the OWASP-default parameters encoded.
	assert.True(t, strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$"), "got %q", hash)
	// The plain password must not appear in the hash.
	assert.NotContains(t, hash, "Password123!")
}

func TestHasher_Check_RoundTrip(t *testing.T) {
	h := newHasher(t)
	hash, err := h.Hash("correct horse battery staple")
	require.NoError(t, err)

	assert.True(t, h.Check("correct horse battery staple", hash))
	assert.False(t, h.Check("wrong password", hash))
	assert.False(t, h.Check("", hash))
}

func TestHasher_Check_DistinctSalts(t *testing.T) {
	h := newHasher(t)
	a, err := h.Hash("same password")
	require.NoError(t, err)
	b, err := h.Hash("same password")
	require.NoError(t, err)

	assert.NotEqual(t, a, b, "two hashes of the same password must differ (random salt)")
	assert.True(t, h.Check("same password", a))
	assert.True(t, h.Check("same password", b))
}

func TestHasher_Check_NoTruncation_LongPassword(t *testing.T) {
	h := newHasher(t)
	// > 72 bytes: bcrypt would truncate these to the same hash; Argon2id must not.
	long := strings.Repeat("a", 200)
	prefix := strings.Repeat("a", 72)

	hash, err := h.Hash(long)
	require.NoError(t, err)

	assert.True(t, h.Check(long, hash), "the full long password must verify")
	assert.False(t, h.Check(prefix, hash), "the 72-byte prefix must NOT verify (no bcrypt-style truncation)")
}

func TestHasher_Check_RejectsUnknownEncoding(t *testing.T) {
	h := newHasher(t)
	assert.False(t, h.Check("anything", "$2a$10$legacybcryptstylehash"))
	assert.False(t, h.Check("anything", "$scrypt$..."))
	assert.False(t, h.Check("anything", "garbage"))
}

func TestNewHasher_ZeroValueFallsBackToDefaults(t *testing.T) {
	h := password.NewHasher(password.Params{})
	// A hash via the fallback hasher must verify under DefaultParams.
	hash, err := h.Hash("Password123!")
	require.NoError(t, err)
	assert.True(t, password.NewHasher(password.DefaultParams()).Check("Password123!", hash))
}

func TestHasher_Check_VerifiesUnderDifferentConfiguredParams(t *testing.T) {
	// Central design invariant: Check re-derives with the hash's OWN params, so
	// a hash produced under one configuration must verify under a Hasher whose
	// configured params differ. If Check ever used h.params instead of the
	// decoded ones, this fails — and so would every future parameter bump.
	producer := password.NewHasher(password.Params{
		Memory: 32768, Iterations: 3, Parallelism: 2, SaltLength: 16, KeyLength: 32,
	})
	hash, err := producer.Hash("Password123!")
	require.NoError(t, err)

	verifier := password.NewHasher(password.DefaultParams()) // different m/t/p
	assert.True(t, verifier.Check("Password123!", hash),
		"a hash must verify using the params encoded in it, not the verifier's")
}

func TestHasher_Check_RejectsMalformedArgon2idMissingParams(t *testing.T) {
	h := newHasher(t)
	// Six segments (so it reaches decodeParams) but the params segment carries
	// only m, leaving t/p zero. Must fail closed — not panic in argon2.IDKey.
	assert.False(t, h.Check("anything", "$argon2id$v=19$m=19456$c2FsdA$a2V5"))
}
