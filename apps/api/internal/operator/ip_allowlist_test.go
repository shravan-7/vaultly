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

type fakeClearer struct {
	err    error
	called bool
}

func (f *fakeClearer) ClearIPAllowlist(context.Context, string, string) (service.Workspace, error) {
	f.called = true
	return service.Workspace{Name: "Acme"}, f.err
}

func TestClearIPAllowlist(t *testing.T) {
	run := func(c *fakeClearer, yes bool, typed string) (string, error) {
		var out bytes.Buffer
		err := operator.ClearIPAllowlist(context.Background(), c, "acme", yes, strings.NewReader(typed), &out)
		return out.String(), err
	}
	c := &fakeClearer{}
	_, err := run(c, false, "other\n")
	require.ErrorIs(t, err, operator.ErrNotConfirmed)
	assert.False(t, c.called)

	out, err := run(c, false, "acme\n")
	require.NoError(t, err)
	assert.Contains(t, out, "Acme can be used from any address")

	out, err = run(&fakeClearer{err: service.ErrNoChange}, true, "")
	require.NoError(t, err)
	assert.Contains(t, out, "has no IP allowlist")

	_, err = run(&fakeClearer{err: service.ErrWorkspaceNotFound}, true, "")
	require.ErrorIs(t, err, operator.ErrNoWorkspace)
}
