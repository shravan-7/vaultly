// Package fakegithub is a small stand-in for GitHub's OAuth app flow and
// the two REST calls sign-in makes (Slice 4.7): /login/oauth/authorize,
// /login/oauth/access_token, /api/user and /api/user/emails. It's strict
// where GitHub is (the redirect URI, client credentials, single-use codes)
// and requires PKCE S256, which the API always sends. Integration tests
// drive it with Approve and Deny; the E2E suite runs it as cmd/fakegithub,
// where its authorization page is a form.
//
// It's for tests only: it signs in whoever it's told to.
package fakegithub

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Parameter names used more than once.
const (
	paramCode  = "code"
	paramError = "error"
	paramState = "state"
)

var (
	errBadAuthRequest = errors.New("fakegithub: bad authorization request")
	errNotOurs        = errors.New("fakegithub: not this server's authorization URL")
)

// Email is one of a user's addresses.
type Email struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// Identity is who signs in at the fake GitHub.
type Identity struct {
	// ID is GitHub's numeric user id; 0 derives one from the first email.
	ID     int64
	Login  string
	Name   string
	Emails []Email
}

// IDFor is the id an Identity without one gets: stable per email, so the
// same person signs in as the same GitHub user.
func IDFor(email string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.ToLower(email)))
	return int64(h.Sum64()>>2) + 1
}

type grant struct {
	redirectURI string
	challenge   string
	identity    Identity
}

// Server is the fake; it's an http.Handler.
type Server struct {
	base         string
	clientID     string
	clientSecret string
	mux          *http.ServeMux

	mu     sync.Mutex
	grants map[string]grant
	tokens map[string]Identity
}

// New returns a fake serving at base for one OAuth app.
func New(base, clientID, clientSecret string) *Server {
	s := &Server{
		base: strings.TrimRight(base, "/"), clientID: clientID, clientSecret: clientSecret,
		mux: http.NewServeMux(), grants: map[string]grant{}, tokens: map[string]Identity{},
	}
	s.mux.HandleFunc("GET /login/oauth/authorize", s.authorizePage)
	s.mux.HandleFunc("POST /login/oauth/authorize", s.authorizeSubmit)
	s.mux.HandleFunc("POST /login/oauth/access_token", s.accessToken)
	s.mux.HandleFunc("GET /api/user", s.user)
	s.mux.HandleFunc("GET /api/user/emails", s.emails)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// APIURL is where the API reads users (GITHUB_API_URL).
func (s *Server) APIURL() string { return s.base + "/api" }

type authRequest struct {
	redirectURI, state, challenge string
}

func (s *Server) checkAuthRequest(q url.Values) (authRequest, error) {
	switch {
	case q.Get("client_id") != s.clientID:
		return authRequest{}, fmt.Errorf("%w: unknown client_id", errBadAuthRequest)
	case q.Get(paramState) == "":
		return authRequest{}, fmt.Errorf("%w: state is required", errBadAuthRequest)
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		return authRequest{}, fmt.Errorf("%w: PKCE S256 is required", errBadAuthRequest)
	case !strings.Contains(" "+q.Get("scope")+" ", " user:email "):
		return authRequest{}, fmt.Errorf("%w: scope must include user:email", errBadAuthRequest)
	}
	redirectURI, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || !redirectURI.IsAbs() {
		return authRequest{}, fmt.Errorf("%w: redirect_uri must be absolute", errBadAuthRequest)
	}
	return authRequest{redirectURI: q.Get("redirect_uri"), state: q.Get(paramState), challenge: q.Get("code_challenge")}, nil
}

// Approve signs id in for the authorization URL the app built and returns
// the callback URL the browser would be sent to.
func (s *Server) Approve(authorizeURL string, id Identity) (string, error) {
	req, err := s.parseAuthorizeURL(authorizeURL)
	if err != nil {
		return "", err
	}
	return s.approve(req, id)
}

// Deny says no, as a user would by canceling, and returns the callback
// URL.
func (s *Server) Deny(authorizeURL string) (string, error) {
	req, err := s.parseAuthorizeURL(authorizeURL)
	if err != nil {
		return "", err
	}
	return callbackURL(req.redirectURI, url.Values{paramError: {"access_denied"}, paramState: {req.state}}), nil
}

func (s *Server) parseAuthorizeURL(authorizeURL string) (authRequest, error) {
	if !strings.HasPrefix(authorizeURL, s.base+"/login/oauth/authorize?") {
		return authRequest{}, fmt.Errorf("%w: %s", errNotOurs, authorizeURL)
	}
	u, err := url.Parse(authorizeURL)
	if err != nil {
		return authRequest{}, err
	}
	return s.checkAuthRequest(u.Query())
}

func (s *Server) approve(req authRequest, id Identity) (string, error) {
	if id.ID == 0 && len(id.Emails) > 0 {
		id.ID = IDFor(id.Emails[0].Email)
	}
	code, err := randomString()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.grants[code] = grant{redirectURI: req.redirectURI, challenge: req.challenge, identity: id}
	s.mu.Unlock()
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
<html lang="en"><head><meta charset="utf-8"><title>Fake GitHub sign-in</title></head>
<body>
<h1>Fake GitHub sign-in</h1>
<p>A test server. Choose who signs in.</p>
<form method="post" action="/login/oauth/authorize?{{.Query}}">
<p><label>Email <input name="email" type="email" required></label></p>
<p><label>Name <input name="name"></label></p>
<p><label>Username <input name="login"></label></p>
<p><label><input name="verified" type="checkbox" checked> Email verified</label></p>
<p><button name="action" value="approve">Authorize</button>
<button name="action" value="deny" formnovalidate>Cancel</button></p>
</form>
</body></html>`))

func (s *Server) authorizePage(w http.ResponseWriter, r *http.Request) {
	if _, err := s.checkAuthRequest(r.URL.Query()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(w, map[string]template.URL{"Query": template.URL(r.URL.RawQuery)}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) authorizeSubmit(w http.ResponseWriter, r *http.Request) {
	req, err := s.checkAuthRequest(r.URL.Query())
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
	email := r.PostForm.Get("email")
	login := r.PostForm.Get("login")
	if login == "" {
		login = strings.SplitN(email, "@", 2)[0]
	}
	target, err := s.approve(req, Identity{
		Login: login, Name: r.PostForm.Get("name"),
		Emails: []Email{{Email: email, Primary: true, Verified: r.PostForm.Get("verified") != ""}},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: a test server, redirecting to the client's redirect_uri as OAuth does
}

// accessToken exchanges a code: GitHub answers 200 with an error body for
// a bad code, and JSON when asked for it.
func (s *Server) accessToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{paramError: "invalid_request"})
		return
	}
	if r.PostForm.Get("client_id") != s.clientID ||
		subtle.ConstantTimeCompare([]byte(r.PostForm.Get("client_secret")), []byte(s.clientSecret)) != 1 {
		writeJSON(w, http.StatusOK, map[string]string{paramError: "incorrect_client_credentials"})
		return
	}
	code := r.PostForm.Get(paramCode)
	s.mu.Lock()
	g, ok := s.grants[code]
	delete(s.grants, code) // single-use, even when the exchange fails
	s.mu.Unlock()
	if !ok || g.redirectURI != r.PostForm.Get("redirect_uri") || !pkceMatches(g.challenge, r.PostForm.Get("code_verifier")) {
		writeJSON(w, http.StatusOK, map[string]string{paramError: "bad_verification_code"})
		return
	}
	token, err := randomString()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	s.tokens[token] = g.identity
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"access_token": token, "token_type": "bearer", "scope": "read:user,user:email"})
}

func (s *Server) identity(r *http.Request) (Identity, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return Identity{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, found := s.tokens[token]
	return id, found
}

func (s *Server) user(w http.ResponseWriter, r *http.Request) {
	id, ok := s.identity(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id.ID, "login": id.Login, "name": id.Name})
}

func (s *Server) emails(w http.ResponseWriter, r *http.Request) {
	id, ok := s.identity(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}
	emails := id.Emails
	if emails == nil {
		emails = []Email{}
	}
	writeJSON(w, http.StatusOK, emails)
}

func pkceMatches(challenge, verifier string) bool {
	if verifier == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("fakegithub: write response: %v", err)
	}
}

func randomString() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
