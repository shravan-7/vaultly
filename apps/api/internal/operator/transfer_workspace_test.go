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

type fakeTransferrer struct {
	err  error
	done bool
}

func (f *fakeTransferrer) Preview(context.Context, string, string) (service.Takeover, error) {
	return service.Takeover{
		Workspace: service.Workspace{Name: "Acme"},
		From:      service.Member{Email: "gone@example.com", Role: service.RoleOwner},
		To:        service.Member{Email: "new@example.com", Role: service.RoleMember},
	}, f.err
}

func (f *fakeTransferrer) TakeOver(context.Context, *service.Takeover, string) error {
	f.done = true
	return nil
}

func TestTransferWorkspace(t *testing.T) {
	run := func(w *fakeTransferrer, yes bool, typed string) (string, error) {
		var out bytes.Buffer
		err := operator.TransferWorkspace(context.Background(), w, "acme", "new@example.com", yes, strings.NewReader(typed), &out)
		return out.String(), err
	}
	w := &fakeTransferrer{}
	out, err := run(w, false, "other\n")
	require.ErrorIs(t, err, operator.ErrNotConfirmed)
	assert.False(t, w.done)
	assert.Contains(t, out, "belongs to gone@example.com")

	out, err = run(w, false, "acme\n")
	require.NoError(t, err)
	assert.True(t, w.done)
	assert.Contains(t, out, "new@example.com now owns Acme")
	assert.Contains(t, out, "set up two-factor")

	w = &fakeTransferrer{err: service.ErrNoChange}
	out, err = run(w, true, "")
	require.NoError(t, err)
	assert.False(t, w.done)
	assert.Contains(t, out, "already owns Acme")

	for from, want := range map[error]error{
		service.ErrWorkspaceNotFound: operator.ErrNoWorkspace, service.ErrUserNotFound: operator.ErrNoAccount,
		service.ErrNewOwnerNotMember: service.ErrNewOwnerNotMember, service.ErrNewOwnerDisabled: service.ErrNewOwnerDisabled,
	} {
		w = &fakeTransferrer{err: from}
		_, err = run(w, true, "")
		require.ErrorIs(t, err, want)
		assert.False(t, w.done)
	}
}
