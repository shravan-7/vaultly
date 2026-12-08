// Package fakeoidc is a small OpenID Connect provider for tests (Slice
// 4.6): discovery, an authorization endpoint, a token endpoint and a key
// set, strict where Google is (PKCE S256, the redirect URI, client
// authentication, single-use codes). Integration tests drive it in-process
// with Approve and Deny; the E2E suite runs it as cmd/fakeoidc, where its
// authorization page is a form: pick an email and continue.
//
// It's for tests only: it signs whatever identity it's told to.
package fakeoidc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const keyID = "fake-1"

// Parameter names used more than once.
const (
	paramCode  = "code"
	paramError = "error"
	paramState = "state"
)

var (
	errBadAuthRequest = errors.New("fakeoidc: bad authorization request")
	errNotOurs        = errors.New("fakeoidc: not this provider's authorization URL")
)

// Identity is who signs in at the fake provider.
type Identity struct {
	Subject       string
	Email         string
	Name          string
	EmailVerified bool
}

// grant is an issued authorization code, waiting to be exchanged.
type grant struct {
	redirectURI string
	challenge   string
	nonce       string
	identity    Identity
}

// Provider is the fake provider; it's an http.Handler.
type Provider struct {
	issuer       string
	clientID     string
	clientSecret string
	key          *rsa.PrivateKey
	mux          *http.ServeMux

	mu     sync.Mutex
	grants map[string]grant
	tamper func(claims jwt.MapClaims)
}

// New returns a provider serving at issuer (its base URL) for one client.
func New(issuer, clientID, clientSecret string) (*Provider, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	p := &Provider{
		issuer: strings.TrimRight(issuer, "/"), clientID: clientID, clientSecret: clientSecret,
		key: key, mux: http.NewServeMux(), grants: map[string]grant{},
	}
	p.mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	p.mux.HandleFunc("GET /jwks", p.jwks)
	p.mux.HandleFunc("GET /authorize", p.authorizePage)
	p.mux.HandleFunc("POST /authorize", p.authorizeSubmit)
	p.mux.HandleFunc("POST /token", p.token)
	return p, nil
}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) { p.mux.ServeHTTP(w, r) }

// Tamper changes the claims of every ID token issued from now on (nil to
// stop): an expired token, another audience, a wrong nonce.
func (p *Provider) Tamper(fn func(claims jwt.MapClaims)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tamper = fn
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                p.issuer,
		"authorization_endpoint":                p.issuer + "/authorize",
		"token_endpoint":                        p.issuer + "/token",
		"jwks_uri":                              p.issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	pub := p.key.PublicKey
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": keyID,
		"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// authRequest is a checked authorization request.
type authRequest struct {
	redirectURI, state, nonce, challenge string
}

// checkAuthRequest checks an authorization request the way Google would,
// requiring PKCE S256, a state and a nonce.
func (p *Provider) checkAuthRequest(q url.Values) (authRequest, error) {
	switch {
	case q.Get("client_id") != p.clientID:
		return authRequest{}, fmt.Errorf("%w: unknown client_id", errBadAuthRequest)
	case q.Get("response_type") != paramCode:
		return authRequest{}, fmt.Errorf("%w: response_type must be code", errBadAuthRequest)
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		return authRequest{}, fmt.Errorf("%w: PKCE S256 is required", errBadAuthRequest)
	case q.Get(paramState) == "":
		return authRequest{}, fmt.Errorf("%w: state is required", errBadAuthRequest)
	case q.Get("nonce") == "":
		return authRequest{}, fmt.Errorf("%w: nonce is required", errBadAuthRequest)
	case !strings.Contains(" "+q.Get("scope")+" ", " openid "):
		return authRequest{}, fmt.Errorf("%w: scope must include openid", errBadAuthRequest)
	}
	redirectURI, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || !redirectURI.IsAbs() {
		return authRequest{}, fmt.Errorf("%w: redirect_uri must be absolute", errBadAuthRequest)
	}
	return authRequest{redirectURI: q.Get("redirect_uri"), state: q.Get(paramState), nonce: q.Get("nonce"), challenge: q.Get("code_challenge")}, nil
}

// Approve signs identity in for the authorization URL the app built and
// returns the callback URL the browser would be sent to.
func (p *Provider) Approve(authorizeURL string, id Identity) (string, error) {
	req, err := p.parseAuthorizeURL(authorizeURL)
	if err != nil {
		return "", err
	}
	return p.approve(req, id)
}

// Deny says no for the authorization URL, as a user would by canceling, and
// returns the callback URL.
func (p *Provider) Deny(authorizeURL string) (string, error) {
	req, err := p.parseAuthorizeURL(authorizeURL)
	if err != nil {
		return "", err
	}
	return callbackURL(req.redirectURI, url.Values{paramError: {"access_denied"}, paramState: {req.state}}), nil
}

func (p *Provider) parseAuthorizeURL(authorizeURL string) (authRequest, error) {
	u, err := url.Parse(authorizeURL)
	if err != nil {
		return authRequest{}, err
	}
	if !strings.HasPrefix(authorizeURL, p.issuer+"/authorize?") {
		return authRequest{}, fmt.Errorf("%w: %s", errNotOurs, authorizeURL)
	}
	return p.checkAuthRequest(u.Query())
}

func (p *Provider) approve(req authRequest, id Identity) (string, error) {
	if id.Subject == "" {
		id.Subject = "sub-" + strings.ToLower(id.Email)
	}
	code, err := randomString()
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	p.grants[code] = grant{redirectURI: req.redirectURI, challenge: req.challenge, nonce: req.nonce, identity: id}
	p.mu.Unlock()
	return callbackURL(req.redirectURI, url.Values{paramCode: {code}, paramState: {req.state}}), nil
}

func callbackURL(redirectURI string, params url.Values) string {
	sep := "?"
	if strings.Contains(redirectURI, "?") {
		sep = "&"
	}
	return redirectURI + sep + params.Encode()
}

var page = template.Must(template.New("authorize").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Fake Google sign-in</title></head>
<body>
<h1>Fake Google sign-in</h1>
<p>A test provider. Choose who signs in.</p>
<form method="post" action="/authorize?{{.Query}}">
<p><label>Email <input name="email" type="email" required></label></p>
<p><label>Name <input name="name"></label></p>
<p><label><input name="email_verified" type="checkbox" checked> Email verified</label></p>
<p><button name="action" value="approve">Continue</button>
<button name="action" value="deny" formnovalidate>Cancel</button></p>
</form>
</body></html>`))

func (p *Provider) authorizePage(w http.ResponseWriter, r *http.Request) {
	if _, err := p.checkAuthRequest(r.URL.Query()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(w, map[string]template.URL{"Query": template.URL(r.URL.RawQuery)}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (p *Provider) authorizeSubmit(w http.ResponseWriter, r *http.Request) {
	req, err := p.checkAuthRequest(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if formErr := r.ParseForm(); formErr != nil {
		http.Error(w, formErr.Error(), http.StatusBadRequest)
		return
	}
	if r.PostForm.Get("action") == "deny" {
		http.Redirect(w, r, callbackURL(req.redirectURI, url.Values{paramError: {"access_denied"}, paramState: {req.state}}), http.StatusFound)
		return
	}
	target, err := p.approve(req, Identity{
		Email: r.PostForm.Get("email"), Name: r.PostForm.Get("name"), EmailVerified: r.PostForm.Get("email_verified") != "",
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: as above
}

// clientAuthenticated checks the client's credentials, sent with HTTP
// Basic auth or in the form.
func (p *Provider) clientAuthenticated(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if ok {
		// RFC 6749 §2.3.1: Basic credentials are form-encoded first.
		var idErr, secretErr error
		id, idErr = url.QueryUnescape(id)
		secret, secretErr = url.QueryUnescape(secret)
		if idErr != nil || secretErr != nil {
			return false
		}
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	return id == p.clientID && subtle.ConstantTimeCompare([]byte(secret), []byte(p.clientSecret)) == 1
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, "invalid_request")
		return
	}
	if !p.clientAuthenticated(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="fake"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{paramError: "invalid_client"})
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		tokenError(w, "unsupported_grant_type")
		return
	}
	code := r.PostForm.Get(paramCode)
	p.mu.Lock()
	g, ok := p.grants[code]
	delete(p.grants, code) // single-use, even when the exchange fails
	tamper := p.tamper
	p.mu.Unlock()
	if !ok || g.redirectURI != r.PostForm.Get("redirect_uri") || !pkceMatches(g.challenge, r.PostForm.Get("code_verifier")) {
		tokenError(w, "invalid_grant")
		return
	}
	idToken, err := p.idToken(&g, tamper)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": "fake-access-token", "token_type": "Bearer", "expires_in": 3600, "id_token": idToken,
	})
}

func pkceMatches(challenge, verifier string) bool {
	if verifier == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func (p *Provider) idToken(g *grant, tamper func(jwt.MapClaims)) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": p.issuer, "sub": g.identity.Subject, "aud": p.clientID,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce": g.nonce,
		"email": g.identity.Email, "email_verified": g.identity.EmailVerified, "name": g.identity.Name,
	}
	if tamper != nil {
		tamper(claims)
	}
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	t.Header["kid"] = keyID
	return t.SignedString(p.key)
}

func tokenError(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{paramError: code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("fakeoidc: write response: %v", err)
	}
}

func randomString() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
