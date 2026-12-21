package operator_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/service"
)

type fakeGranter struct {
	user   service.User
	err    error
	called bool
	label  string
}

func (f *fakeGranter) Grant(_ context.Context, _, actorLabel string) (service.User, error) {
	f.called, f.label = true, actorLabel
	return f.user, f.err
}

func TestMakeAdmin(t *testing.T) {
	ctx := context.Background()
	t.Run("asks for the address back", func(t *testing.T) {
		g := &fakeGranter{user: service.User{Email: "ada@example.com"}}
		var out bytes.Buffer
		err := operator.MakeAdmin(ctx, g, "ada@example.com", false, strings.NewReader("someone@else\n"), &out)
		require.ErrorIs(t, err, operator.ErrNotConfirmed)
		assert.False(t, g.called)

		require.NoError(t, operator.MakeAdmin(ctx, g, "ada@example.com", false, strings.NewReader("ADA@example.com\n"), &out))
		assert.Equal(t, operator.MakeAdminActor, g.label)
		assert.Contains(t, out.String(), "is an instance admin")
	})
	t.Run("already one", func(t *testing.T) {
		g := &fakeGranter{user: service.User{Email: "ada@example.com"}, err: service.ErrNoChange}
		var out bytes.Buffer
		require.NoError(t, operator.MakeAdmin(ctx, g, "ada@example.com", true, nil, &out))
		assert.Contains(t, out.String(), "already")
	})
	t.Run("no account", func(t *testing.T) {
		g := &fakeGranter{err: service.ErrUserNotFound}
		err := operator.MakeAdmin(ctx, g, "nobody@example.com", true, nil, &bytes.Buffer{})
		require.ErrorIs(t, err, operator.ErrNoAccount)
	})
	t.Run("a disabled account is enabled", func(t *testing.T) {
		g := &fakeGranter{user: service.User{Email: "ada@example.com", Disabled: true}}
		var out bytes.Buffer
		require.NoError(t, operator.MakeAdmin(ctx, g, "ada@example.com", true, nil, &out))
		assert.Contains(t, out.String(), "enabled again")
	})
}
