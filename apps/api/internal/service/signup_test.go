package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// signupStoreStub answers the policy's questions from fixed values.
type signupStoreStub struct {
	anyUser bool
	invited map[string]bool
	locked  int
	err     error
}

func (s *signupStoreStub) LockSignups(context.Context) error {
	s.locked++
	return s.err
}

func (s *signupStoreStub) AnyUserExists(context.Context) (bool, error) { return s.anyUser, s.err }

func (s *signupStoreStub) HasPendingInvite(_ context.Context, email string) (bool, error) {
	return s.invited[email], s.err
}

// admit runs the policy and reports whether create ran.
func admit(p *service.SignupPolicy, email string) (bool, error) {
	return admitVia(p, email, service.MethodPassword)
}

// admitVia is admit for a sign-up with method.
func admitVia(p *service.SignupPolicy, email, method string) (bool, error) {
	created := false
	err := p.Admit(context.Background(), email, method, func(context.Context) error {
		created = true
		return nil
	})
	return created, err
}

func TestSignupPolicy_Modes(t *testing.T) {
	cases := []struct {
		name    string
		rules   service.SignupRules
		anyUser bool
		email   string
		want    error
	}{
		{"open admits anyone", service.SignupRules{Mode: service.SignupOpen}, true, "ada@example.com", nil},
		{"invite admits an invited email", service.SignupRules{Mode: service.SignupInvite}, true, "invited@example.com", nil},
		{"invite refuses an uninvited email", service.SignupRules{Mode: service.SignupInvite}, true, "ada@example.com", service.ErrSignupInviteRequired},
		{"closed refuses", service.SignupRules{Mode: service.SignupClosed}, true, "invited@example.com", service.ErrSignupClosed},
		{"an unknown mode fails closed", service.SignupRules{Mode: "maybe"}, true, "ada@example.com", service.ErrSignupClosed},
		{"closed admits the first account", service.SignupRules{Mode: service.SignupClosed}, false, "ada@example.com", nil},
		{"invite admits the first account", service.SignupRules{Mode: service.SignupInvite}, false, "ada@example.com", nil},
		{"a listed domain", service.SignupRules{Mode: service.SignupOpen, Domains: []string{"example.com"}}, true, "Ada@EXAMPLE.com", nil},
		{"an unlisted domain", service.SignupRules{Mode: service.SignupOpen, Domains: []string{"example.com"}}, true, "ada@evil.com", service.ErrSignupDomainNotAllowed},
		{"a subdomain isn't the domain", service.SignupRules{Mode: service.SignupOpen, Domains: []string{"example.com"}}, true, "ada@eu.example.com", service.ErrSignupDomainNotAllowed},
		{"the domain list applies to the first account", service.SignupRules{Mode: service.SignupClosed, Domains: []string{"example.com"}}, false, "ada@evil.com", service.ErrSignupDomainNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &signupStoreStub{anyUser: tc.anyUser, invited: map[string]bool{"invited@example.com": true}}
			p := service.NewSignupPolicy(store, mock.Transactor{}, tc.rules)
			created, err := admit(p, tc.email)
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
				assert.False(t, created, "a refused signup creates nothing")
				return
			}
			require.NoError(t, err)
			assert.True(t, created)
			assert.Equal(t, 1, store.locked, "admitted under the signup lock")
		})
	}
}

// A store failure refuses the signup rather than admitting it.
func TestSignupPolicy_StoreErrorRefuses(t *testing.T) {
	boom := errors.New("db down")
	p := service.NewSignupPolicy(&signupStoreStub{err: boom}, mock.Transactor{}, service.SignupRules{Mode: service.SignupOpen})
	created, err := admit(p, "ada@example.com")
	require.ErrorIs(t, err, boom)
	assert.False(t, created)
}

func TestSignupPolicy_Status(t *testing.T) {
	store := &signupStoreStub{}
	p := service.NewSignupPolicy(store, mock.Transactor{}, service.SignupRules{Mode: service.SignupInvite, Domains: []string{"example.com"}})
	st, err := p.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, service.SignupStatus{Mode: service.SignupInvite, SetupRequired: true, DomainsRestricted: true}, st)

	store.anyUser = true
	p.SetRules(service.SignupRules{Mode: service.SignupOpen})
	st, err = p.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, service.SignupStatus{Mode: service.SignupOpen}, st)
}

// With single sign-on required, only the provider makes accounts, except
// the instance's first (ADR-072).
func TestSignupPolicy_SSORequired(t *testing.T) {
	store := &signupStoreStub{anyUser: true}
	p := service.NewSignupPolicy(store, mock.Transactor{}, service.SignupRules{Mode: service.SignupOpen})
	p.SetSSO(service.NewSSOPolicy(nil, true))

	for _, method := range []string{service.MethodPassword, service.ProviderGoogle, service.ProviderGitHub} {
		created, err := admitVia(p, "ada@example.com", method)
		require.ErrorIs(t, err, service.ErrSSORequired, method)
		assert.False(t, created, method)
	}
	created, err := admitVia(p, "ada@example.com", service.ProviderOIDC)
	require.NoError(t, err)
	assert.True(t, created)

	store.anyUser = false
	created, err = admitVia(p, "ada@example.com", service.MethodPassword)
	require.NoError(t, err, "the first account sets the instance up")
	assert.True(t, created)

	// Invite-only still applies to the provider.
	store.anyUser = true
	p.SetRules(service.SignupRules{Mode: service.SignupInvite})
	_, err = admitVia(p, "ada@example.com", service.ProviderOIDC)
	require.ErrorIs(t, err, service.ErrSignupInviteRequired)
}
