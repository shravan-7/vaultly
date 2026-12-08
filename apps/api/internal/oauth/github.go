package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/oauth2"

	"github.com/shravan-7/vaultly/internal/service"
)

// GitHub's own addresses: the web origin (authorization and the code
// exchange) and the REST API.
const (
	GitHubURL    = "https://github.com"
	GitHubAPIURL = "https://api.github.com"
)

// maxGitHubBody bounds a GitHub API response read.
const maxGitHubBody = 1 << 20

var (
	errGitHubStatus  = errors.New("oauth: github api answered")
	errGitHubNoToken = errors.New("oauth: github gave no access token")
	errGitHubNoID    = errors.New("oauth: github user has no id")
)

// GitHubConfig configures the GitHub client.
type GitHubConfig struct {
	// URL is GitHub's web origin and APIURL its REST API: GitHubURL and
	// GitHubAPIURL in production, a fake in tests.
	URL          string
	APIURL       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the API's callback, registered with the OAuth app.
	RedirectURL string
}

// GitHub satisfies service.OAuthProvider for a GitHub OAuth app (Slice
// 4.7, ADR-054). GitHub has no ID token: the identity comes from GET /user
// (its numeric id is the subject) and the email from GET /user/emails, the
// primary address and only if GitHub verified it. The access token is used
// for those two calls and dropped.
type GitHub struct {
	cfg    *oauth2.Config
	api    string
	client *http.Client
}

// NewGitHub returns a GitHub client.
func NewGitHub(c *GitHubConfig) *GitHub {
	base := strings.TrimRight(c.URL, "/")
	return &GitHub{
		cfg: &oauth2.Config{
			ClientID:     c.ClientID,
			ClientSecret: c.ClientSecret,
			RedirectURL:  c.RedirectURL,
			Endpoint: oauth2.Endpoint{
				AuthURL:   base + "/login/oauth/authorize",
				TokenURL:  base + "/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
			Scopes: []string{"read:user", "user:email"},
		},
		api:    strings.TrimRight(c.APIURL, "/"),
		client: &http.Client{Timeout: providerTimeout},
	}
}

// AuthCodeURL builds the authorization URL with the state and a PKCE S256
// challenge. GitHub has no ID token, so the nonce isn't sent: the state and
// PKCE carry the flow.
func (g *GitHub) AuthCodeURL(_ context.Context, state, _, verifier string) (string, error) {
	return g.cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), nil
}

// githubUser is the part of GET /user used.
type githubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
}

// githubEmail is one entry of GET /user/emails.
type githubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// Exchange redeems code with verifier and reads who signed in.
func (g *GitHub) Exchange(ctx context.Context, code, verifier, _ string) (service.OAuthIdentity, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.client)
	token, err := g.cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return service.OAuthIdentity{}, fmt.Errorf("oauth: github exchange: %w", err)
	}
	if token.AccessToken == "" {
		return service.OAuthIdentity{}, errGitHubNoToken
	}
	var user githubUser
	if err := g.get(ctx, token.AccessToken, "/user", &user); err != nil {
		return service.OAuthIdentity{}, err
	}
	if user.ID == 0 {
		return service.OAuthIdentity{}, errGitHubNoID
	}
	var emails []githubEmail
	if err := g.get(ctx, token.AccessToken, "/user/emails", &emails); err != nil {
		return service.OAuthIdentity{}, err
	}
	identity := service.OAuthIdentity{Subject: strconv.FormatInt(user.ID, 10), Name: user.Name}
	if identity.Name == "" {
		identity.Name = user.Login
	}
	for _, e := range emails {
		if e.Primary {
			identity.Email, identity.EmailVerified = e.Email, e.Verified
			break
		}
	}
	return identity, nil
}

// closeBody closes a response body that was only read: a failure to close
// it changes nothing.
func closeBody(body io.Closer) {
	if err := body.Close(); err != nil {
		return
	}
}

// get reads a GitHub API resource into out.
func (g *GitHub) get(ctx context.Context, token, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.api+path, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-Github-Api-Version", "2022-11-28")
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("oauth: github %s: %w", path, err)
	}
	defer closeBody(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w %d for %s", errGitHubStatus, resp.StatusCode, path)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxGitHubBody)).Decode(out)
}
