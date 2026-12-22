// Package oauth is provider sign-in's plumbing (Slice 4.6, ADR-053): the
// OpenID Connect client that builds authorization URLs and checks ID
// tokens, for Google and for any other provider (Slice 9.4, ADR-072); the
// GitHub client; and the Redis store for flows in progress.
package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/shravan-7/vaultly/internal/service"
)

// GoogleIssuer is Google's OpenID Connect issuer.
const GoogleIssuer = "https://accounts.google.com"

// providerTimeout bounds each call to the provider (discovery, the code
// exchange, fetching signing keys).
const providerTimeout = 10 * time.Second

var (
	errNonceMismatch = errors.New("oauth: ID token nonce mismatch")
	errNoIDToken     = errors.New("oauth: no id_token in token response")
	errNoSubject     = errors.New("oauth: ID token has no subject")
)

// Config configures an OIDC client.
type Config struct {
	// Issuer is the provider's issuer URL; its discovery document says
	// where everything else is. GoogleIssuer in production.
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the API's callback, registered with the provider.
	RedirectURL string
	// Prompt is the authorization request's prompt parameter, if any
	// ("select_account" for Google: pick which account rather than sign in
	// silently with whichever is open).
	Prompt string
	// TrustEmail accepts an email the ID token says nothing about: no
	// email_verified claim at all (Entra ID sends none). An email the claim
	// marks unverified is refused either way (ADR-072).
	TrustEmail bool
}

// OIDC satisfies service.OAuthProvider. The provider's discovery document
// is fetched on first use, and again after a failure, so the API starts
// even while the provider is unreachable.
type OIDC struct {
	cfg    Config
	client *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
}

// NewOIDC returns an OIDC client for cfg.
func NewOIDC(cfg *Config) *OIDC {
	return &OIDC{cfg: *cfg, client: &http.Client{Timeout: providerTimeout}}
}

func (o *OIDC) ctx(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, o.client)
}

// discover returns the provider, fetching its discovery document once.
func (o *OIDC) discover(ctx context.Context) (*oidc.Provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	// The key set fetches signing keys later with this context's client,
	// so it must outlive the request: only the client is carried over.
	p, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), o.client), o.cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oauth: discover %s: %w", o.cfg.Issuer, err)
	}
	o.provider = p
	return p, nil
}

func (o *OIDC) oauth2Config(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     o.cfg.ClientID,
		ClientSecret: o.cfg.ClientSecret,
		RedirectURL:  o.cfg.RedirectURL,
		Endpoint:     p.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

// AuthCodeURL builds the authorization URL: the state, the nonce, and a
// PKCE S256 challenge for verifier.
func (o *OIDC) AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	p, err := o.discover(ctx)
	if err != nil {
		return "", err
	}
	opts := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if o.cfg.Prompt != "" {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", o.cfg.Prompt))
	}
	return o.oauth2Config(p).AuthCodeURL(state, opts...), nil
}

// idClaims are the ID token claims used, named as OpenID Connect names
// them.
type idClaims struct {
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"` //nolint:tagliatelle // the standard OIDC claim name
	Name          string `json:"name"`
}

// Exchange redeems code with verifier and checks the ID token: its
// signature against the provider's keys, issuer, audience (this client),
// expiry, and that its nonce is the flow's.
func (o *OIDC) Exchange(ctx context.Context, code, verifier, nonce string) (service.OAuthIdentity, error) {
	p, err := o.discover(ctx)
	if err != nil {
		return service.OAuthIdentity{}, err
	}
	token, err := o.oauth2Config(p).Exchange(o.ctx(ctx), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return service.OAuthIdentity{}, fmt.Errorf("oauth: exchange code: %w", err)
	}
	rawID, ok := token.Extra("id_token").(string)
	if !ok || rawID == "" {
		return service.OAuthIdentity{}, errNoIDToken
	}
	idToken, err := p.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}).Verify(o.ctx(ctx), rawID)
	if err != nil {
		return service.OAuthIdentity{}, fmt.Errorf("oauth: verify id token: %w", err)
	}
	if idToken.Nonce == "" || idToken.Nonce != nonce {
		return service.OAuthIdentity{}, errNonceMismatch
	}
	// The subject is the identity: without one there's nothing to match.
	if idToken.Subject == "" {
		return service.OAuthIdentity{}, errNoSubject
	}
	var claims idClaims
	if err := idToken.Claims(&claims); err != nil {
		return service.OAuthIdentity{}, fmt.Errorf("oauth: read id token claims: %w", err)
	}
	return service.OAuthIdentity{
		Subject:       idToken.Subject,
		Email:         claims.Email,
		EmailVerified: emailVerified(claims.EmailVerified, o.cfg.TrustEmail),
		Name:          claims.Name,
	}, nil
}

// emailVerified reads the email_verified claim: what it says when it's
// there, and trust when the provider didn't send one.
func emailVerified(claim any, trust bool) bool {
	if claim == nil {
		return trust
	}
	return isTrue(claim)
}

// isTrue reads email_verified, which some providers send as the string
// "true".
func isTrue(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true"
	default:
		return false
	}
}
