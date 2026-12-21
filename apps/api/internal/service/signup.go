package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
)

// Signup modes (ADR-056): who may create an account on this instance.
const (
	SignupOpen   = "open"   // anyone
	SignupInvite = "invite" // only an email with a pending workspace invitation
	SignupClosed = "closed" // nobody
)

var (
	// ErrSignupClosed: the instance doesn't take new accounts.
	ErrSignupClosed = errors.New("signup is closed on this instance")
	// ErrSignupInviteRequired: invite-only, and the email has no pending
	// invitation.
	ErrSignupInviteRequired = errors.New("signup needs a pending invitation")
	// ErrSignupDomainNotAllowed: the email's domain isn't on the list.
	ErrSignupDomainNotAllowed = errors.New("signup is limited to other email domains")
)

// SignupStore is what the signup policy reads.
type SignupStore interface {
	// LockSignups serializes signups for the rest of the transaction, so two
	// "first accounts" can't both be admitted.
	LockSignups(ctx context.Context) error
	// AnyUserExists reports whether the instance has any account.
	AnyUserExists(ctx context.Context) (bool, error)
	// HasPendingInvite reports whether email has an open invitation (not
	// accepted, revoked or expired) to a live workspace.
	HasPendingInvite(ctx context.Context, email string) (bool, error)
}

// SignupRules are the operator's settings (SIGNUP_MODE and
// SIGNUP_ALLOWED_DOMAINS).
type SignupRules struct {
	Mode string
	// Domains, lower-cased; empty allows every domain.
	Domains []string
}

// SignupPolicy decides whether an email may create an account (ADR-056).
//   - The first account on an empty instance is always admitted, whatever
//     the mode, so a closed or invite-only instance can be set up. The domain
//     list still applies to it.
//   - Otherwise: open admits anyone, invite only an email with a pending
//     invitation, closed nobody; and the email's domain must be on the list,
//     when there is one.
//
// Password registration and social sign-up both go through Admit.
type SignupPolicy struct {
	store SignupStore
	tx    Transactor
	rules atomic.Pointer[SignupRules]
	// sso refuses a new account that doesn't come through single sign-on
	// when it's required (ADR-072). Nil: off.
	sso *SSOPolicy
}

// SetSSO sets the single sign-on policy new accounts are held to.
func (p *SignupPolicy) SetSSO(sso *SSOPolicy) {
	p.sso = sso
}

// SSO returns the single sign-on policy, or nil.
func (p *SignupPolicy) SSO() *SSOPolicy {
	return p.sso
}

// NewSignupPolicy returns the policy for rules.
func NewSignupPolicy(store SignupStore, tx Transactor, rules SignupRules) *SignupPolicy {
	p := &SignupPolicy{store: store, tx: tx}
	p.SetRules(rules)
	return p
}

// SetRules replaces the rules. The instance reads them once at startup; tests
// switch modes with it.
func (p *SignupPolicy) SetRules(rules SignupRules) {
	r := SignupRules{Mode: rules.Mode, Domains: slices.Clone(rules.Domains)}
	p.rules.Store(&r)
}

// Rules returns the current rules.
func (p *SignupPolicy) Rules() SignupRules {
	return *p.rules.Load()
}

// Admit runs create inside a transaction once email is admitted, holding the
// signup lock until it commits. create must make the account in that
// transaction (it receives the transaction's context), so the first-account
// rule can't admit two accounts at once. method is how the account signs
// up: MethodPassword or a provider's name.
func (p *SignupPolicy) Admit(ctx context.Context, email, method string, create func(ctx context.Context) error) error {
	return p.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := p.check(ctx, email, method); err != nil {
			return err
		}
		return create(ctx)
	})
}

// check decides, under the signup lock, whether email may sign up.
func (p *SignupPolicy) check(ctx context.Context, email, method string) error {
	rules := p.Rules()
	if !domainAllowed(email, rules.Domains) {
		return ErrSignupDomainNotAllowed
	}
	if err := p.store.LockSignups(ctx); err != nil {
		return err
	}
	anyUser, err := p.store.AnyUserExists(ctx)
	if err != nil {
		return err
	}
	if !anyUser {
		return nil // the first account sets the instance up
	}
	if err := p.sso.CheckSignup(method); err != nil {
		return err
	}
	switch rules.Mode {
	case SignupOpen:
		return nil
	case SignupInvite:
		invited, err := p.store.HasPendingInvite(ctx, email)
		if err != nil {
			return err
		}
		if !invited {
			return ErrSignupInviteRequired
		}
		return nil
	default: // closed, or anything unexpected: fail closed
		return ErrSignupClosed
	}
}

// SignupStatus is what the sign-up page needs to know before anyone types:
// the mode, whether this would be the instance's first account, and whether
// domains are restricted (the list itself isn't disclosed).
type SignupStatus struct {
	Mode              string
	SetupRequired     bool
	DomainsRestricted bool
}

// Status reports the instance's signup status.
func (p *SignupPolicy) Status(ctx context.Context) (SignupStatus, error) {
	rules := p.Rules()
	anyUser, err := p.store.AnyUserExists(ctx)
	if err != nil {
		return SignupStatus{}, err
	}
	return SignupStatus{Mode: rules.Mode, SetupRequired: !anyUser, DomainsRestricted: len(rules.Domains) > 0}, nil
}

// DomainAllowed reports whether SIGNUP_ALLOWED_DOMAINS admits email. A
// changed address must pass it too (Slice 7.2); the mode doesn't apply to
// an account that already exists.
func (p *SignupPolicy) DomainAllowed(email string) bool {
	return domainAllowed(email, p.Rules().Domains)
}

// domainAllowed reports whether email's domain is in domains (an exact,
// case-insensitive match; subdomains must be listed). An empty list allows
// every domain.
func domainAllowed(email string, domains []string) bool {
	if len(domains) == 0 {
		return true
	}
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return false
	}
	return slices.Contains(domains, strings.ToLower(email[at+1:]))
}
