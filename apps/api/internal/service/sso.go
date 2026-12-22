package service

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/google/uuid"
)

// Single sign-on (Slice 9.4, ADR-072). With SSO_REQUIRED on:
//   - a new account comes through the OpenID Connect provider (the
//     instance's first account excepted, so it can be set up with a
//     password and an admin always has one);
//   - an account linked to the provider signs in only through it, not with
//     a password or another provider, and can't unlink it;
//   - an account not linked yet still signs in as before, and the web app
//     asks it to link before anything else;
//   - instance admins are exempt from all of it, so a broken provider
//     can't lock everyone out.

// ErrSSORequired: the instance signs in through single sign-on, and this
// way in isn't open to this account (or to new accounts).
var ErrSSORequired = errors.New("this instance signs in through single sign-on")

// SSOLinks reads whether an account is linked to a provider.
type SSOLinks interface {
	ListOAuthAccounts(ctx context.Context, userID uuid.UUID) ([]OAuthAccount, error)
}

// SSOPolicy enforces SSO_REQUIRED. The zero value (and a nil policy) is
// off.
type SSOPolicy struct {
	links    SSOLinks
	required atomic.Bool
}

// NewSSOPolicy returns the policy, reading links from links.
func NewSSOPolicy(links SSOLinks, required bool) *SSOPolicy {
	p := &SSOPolicy{links: links}
	p.required.Store(required)
	return p
}

// Required reports whether SSO_REQUIRED is on.
func (p *SSOPolicy) Required() bool {
	return p != nil && p.required.Load()
}

// SetRequired turns it on or off. The instance reads it once at startup;
// tests switch it.
func (p *SSOPolicy) SetRequired(on bool) {
	p.required.Store(on)
}

// Linked reports whether the account is linked to the OpenID Connect
// provider.
func (p *SSOPolicy) Linked(ctx context.Context, userID uuid.UUID) (bool, error) {
	accounts, err := p.links.ListOAuthAccounts(ctx, userID)
	if err != nil {
		return false, err
	}
	for i := range accounts {
		if accounts[i].Provider == ProviderOIDC {
			return true, nil
		}
	}
	return false, nil
}

// CheckSignIn decides whether user may sign in with method ("password",
// or a provider's name): ErrSSORequired when SSO is required, the method
// isn't the OpenID Connect provider, user isn't an instance admin, and
// user is linked to the provider.
func (p *SSOPolicy) CheckSignIn(ctx context.Context, user *User, method string) error {
	if !p.Required() || method == ProviderOIDC || user.IsInstanceAdmin {
		return nil
	}
	linked, err := p.Linked(ctx, user.ID)
	if err != nil {
		return err
	}
	if linked {
		return ErrSSORequired
	}
	return nil
}

// CheckSignup decides whether a new account (not the instance's first)
// may be made with method.
func (p *SSOPolicy) CheckSignup(method string) error {
	if p.Required() && method != ProviderOIDC {
		return ErrSSORequired
	}
	return nil
}

// LinkRequired reports whether user still has to link the provider: SSO
// is required, user isn't an instance admin, and isn't linked.
func (p *SSOPolicy) LinkRequired(ctx context.Context, user *User) (bool, error) {
	if !p.Required() || user.IsInstanceAdmin {
		return false, nil
	}
	linked, err := p.Linked(ctx, user.ID)
	return !linked, err
}
