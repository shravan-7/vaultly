package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func from(ip string) context.Context {
	return service.WithRequestInfo(context.Background(), service.RequestInfo{IP: ip})
}

func TestIPAllowlist_Ranges(t *testing.T) {
	svc := newWorkspaceService()
	owner := uuid.New()
	ws, err := svc.Create(from("203.0.113.9"), owner, "Acme", "")
	require.NoError(t, err)

	l, err := svc.SetIPAllowlist(from("203.0.113.9"), owner, ws.ID,
		[]string{" 203.0.113.7/24 ", "203.0.113.0/24", "2001:db8::1", "::ffff:10.1.2.3", "::ffff:192.168.0.0/112"}, []string{"198.51.100.4"})
	require.NoError(t, err)
	assert.Equal(t, []string{"203.0.113.0/24", "2001:db8::1/128", "10.1.2.3/32", "192.168.0.0/16"}, service.IPRangeStrings(l.People))
	assert.Equal(t, []string{"198.51.100.4/32"}, service.IPRangeStrings(l.ServiceAccounts))

	for ip, want := range map[string]struct{ person, account bool }{
		"203.0.113.200":   {person: true},
		"::ffff:10.1.2.3": {person: true},
		"192.168.77.1":    {person: true},
		"2001:db8::1":     {person: true},
		"2001:db8::2":     {},
		"198.51.100.4":    {account: true},
		"":                {},
		"not an address":  {},
	} {
		_, err = svc.Authorize(from(ip), owner, ws.ID)
		assert.Equal(t, want.person, err == nil, "a person from %q", ip)
		_, err = svc.Authorize(service.AsServiceAccount(from(ip)), owner, ws.ID)
		assert.Equal(t, want.account, err == nil, "a service account from %q", ip)
	}

	// Not being a member is said first: the address is none of a stranger's
	// business.
	_, err = svc.Authorize(from("192.0.2.1"), uuid.New(), ws.ID)
	require.ErrorIs(t, err, service.ErrWorkspaceForbidden)
}

func TestIPAllowlist_Refuses(t *testing.T) {
	svc := newWorkspaceService()
	owner := uuid.New()
	here := from("203.0.113.9")
	ws, err := svc.Create(here, owner, "Acme", "")
	require.NoError(t, err)
	set := func(ctx context.Context, people, accounts []string) error {
		_, err := svc.SetIPAllowlist(ctx, owner, ws.ID, people, accounts)
		return err
	}
	require.ErrorIs(t, set(here, []string{"198.51.100.0/24"}, nil), service.ErrIPAllowlistLocksOut)
	require.ErrorIs(t, set(from(""), []string{"198.51.100.0/24"}, nil), service.ErrIPAllowlistLocksOut)
	require.NoError(t, set(here, nil, []string{"198.51.100.0/24"}), "service accounts' list isn't theirs to be in")
	require.ErrorIs(t, set(here, make([]string, service.MaxIPRanges+1), nil), service.ErrTooManyIPRanges)
	for _, bad := range []string{"", "acme.example", "10.0.0.0/33", "10.0.0.1-10.0.0.9", "::ffff:0:0/90", "fe80::1%eth0/64"} {
		var invalid *service.InvalidIPRangeError
		require.ErrorAs(t, set(here, []string{bad}, nil), &invalid, "%q", bad)
		assert.False(t, invalid.ServiceAccounts)
		require.ErrorAs(t, set(here, nil, []string{bad}), &invalid, "%q", bad)
		assert.True(t, invalid.ServiceAccounts)
	}
}

func TestIPAllowlist_OperatorClears(t *testing.T) {
	audit := mock.NewAuditStore()
	svc, _ := newWorkspaceServiceWith(audit, mock.NewTransactor())
	owner := uuid.New()
	ws, err := svc.Create(from("203.0.113.9"), owner, "Acme", "acme")
	require.NoError(t, err)
	_, err = svc.ClearIPAllowlist(context.Background(), "acme", "operator")
	require.ErrorIs(t, err, service.ErrNoChange)
	_, err = svc.SetIPAllowlist(from("203.0.113.9"), owner, ws.ID, []string{"203.0.113.9"}, nil)
	require.NoError(t, err)

	_, err = svc.Authorize(from("192.0.2.1"), owner, ws.ID)
	var blocked *service.IPNotAllowedError
	require.ErrorAs(t, err, &blocked)
	_, err = svc.ClearIPAllowlist(context.Background(), "acme", "operator")
	require.NoError(t, err)
	_, err = svc.Authorize(from("192.0.2.1"), owner, ws.ID)
	require.NoError(t, err)
	_, err = svc.ClearIPAllowlist(context.Background(), "nobody", "operator")
	require.ErrorIs(t, err, service.ErrWorkspaceNotFound)
}
