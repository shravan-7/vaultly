package service

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A token store that fails the test if it's reached: malformed bearers
// must be refused before any lookup.
type unreachableTokenStore struct {
	ServiceAccountStore
	t *testing.T
}

func (s unreachableTokenStore) Authenticate(context.Context, []byte) (ServiceTokenIdentity, error) {
	s.t.Fatal("a malformed token reached the store")
	return ServiceTokenIdentity{}, nil
}

func TestWellFormedServiceToken(t *testing.T) {
	minted, _, err := newServiceTokenValue()
	require.NoError(t, err)
	assert.True(t, wellFormedServiceToken(minted))

	body := strings.Repeat("a", 43)
	for name, bearer := range map[string]string{
		"no prefix":    "xyz_" + body,
		"short":        ServiceTokenPrefix + body[:42],
		"long":         ServiceTokenPrefix + body + "a",
		"padding":      ServiceTokenPrefix + body[:42] + "=",
		"std alphabet": ServiceTokenPrefix + body[:42] + "+",
		"non-ascii":    ServiceTokenPrefix + body[:41] + "é",
		"prefix only":  ServiceTokenPrefix,
		"empty":        "",
	} {
		assert.False(t, wellFormedServiceToken(bearer), name)
	}
}

func TestServiceTokenAuthenticator_RefusesMalformedWithoutLookup(t *testing.T) {
	auth := NewServiceTokenAuthenticator(unreachableTokenStore{t: t})
	_, err := auth.Authenticate(t.Context(), ServiceTokenPrefix+strings.Repeat("a", 300))
	assert.ErrorIs(t, err, ErrInvalidServiceToken)
}
