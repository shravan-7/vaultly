// Package client talks to the Vaultly API (/api/v1) for the CLI.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// APIError is an error the API answered with; Message is its own words,
// which the CLI prints.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("the server answered %d", e.Status)
}

// IsCode reports whether err is an API error with code.
func IsCode(err error, code string) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

// Client is an API client for one server. Bearer supplies the token for
// each authenticated request; Workspace, when set, is sent as
// X-Workspace-ID.
type Client struct {
	base      string
	http      *http.Client
	userAgent string
	Bearer    func(ctx context.Context) (string, error)
	Workspace string
}

// New returns a client for server, the API's origin
// ("https://vault.example.com"); a trailing /api/v1 is accepted.
func New(server, userAgent string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(server, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("server %q isn't an http(s) URL, e.g. https://vault.example.com", server)
	}
	u.Path = strings.TrimSuffix(u.Path, "/api/v1")
	return &Client{
		base:      u.String() + "/api/v1",
		http:      &http.Client{Timeout: 30 * time.Second},
		userAgent: userAgent,
	}, nil
}

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// do sends one request and decodes the envelope's data into out (if not
// nil). authed requests carry the bearer token.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any, authed bool) error {
	req, err := c.newRequest(ctx, method, path, query, body)
	if err != nil {
		return err
	}
	if authed {
		if authErr := c.authorize(ctx, req); authErr != nil {
			return authErr
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach %s: %w", c.base, err)
	}
	defer res.Body.Close() //nolint:errcheck // the body is read in full below; closing it can't fail usefully
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return err
	}
	return c.decode(res.StatusCode, raw, out)
}

func (c *Client) newRequest(ctx context.Context, method, path string, query url.Values, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (c *Client) authorize(ctx context.Context, req *http.Request) error {
	if c.Bearer == nil {
		return errors.New("not signed in: run vaultly login, or set VAULTLY_TOKEN")
	}
	token, err := c.Bearer(ctx)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if c.Workspace != "" {
		req.Header.Set("X-Workspace-Id", c.Workspace)
	}
	return nil
}

// decode reads the envelope: the API's error as an *APIError, or data
// into out.
func (c *Client) decode(status int, raw []byte, out any) error {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if status >= http.StatusMultipleChoices {
			return &APIError{Status: status}
		}
		return fmt.Errorf("unexpected answer from %s: %w", c.base, err)
	}
	if status >= http.StatusMultipleChoices || env.Error != nil {
		apiErr := &APIError{Status: status}
		if env.Error != nil {
			apiErr.Code, apiErr.Message = env.Error.Code, env.Error.Message
		}
		return apiErr
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// DeviceStart is a device login waiting for approval.
type DeviceStart struct {
	DeviceCode      string `json:"deviceCode"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"`
	Interval        int    `json:"interval"`
}

// User is the signed-in person.
type User struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"fullName"`
}

// Session is what an approved device login receives.
type Session struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresAt    string `json:"expiresAt"`
	User         User   `json:"user"`
}

// StartDeviceLogin asks for a pair of codes.
func (c *Client) StartDeviceLogin(ctx context.Context) (DeviceStart, error) {
	var out DeviceStart
	err := c.do(ctx, http.MethodPost, "/auth/device", nil, nil, &out, false)
	return out, err
}

// PollDeviceLogin polls once. Until approval it's an *APIError with code
// authorization_pending or slow_down; access_denied and expired_token end
// the login.
func (c *Client) PollDeviceLogin(ctx context.Context, deviceCode string) (Session, error) {
	var out Session
	err := c.do(ctx, http.MethodPost, "/auth/device/token", nil, map[string]string{"deviceCode": deviceCode}, &out, false)
	return out, err
}

// Refreshed is a rotated session.
type Refreshed struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresAt    string `json:"expiresAt"`
}

// Refresh rotates a refresh token for a new pair.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (Refreshed, error) {
	var out Refreshed
	err := c.do(ctx, http.MethodPost, "/auth/refresh", nil, map[string]string{"refreshToken": refreshToken}, &out, false)
	return out, err
}

// Logout ends the session behind the current access token.
func (c *Client) Logout(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/auth/logout", nil, nil, nil, true)
}

// Me is the signed-in person.
func (c *Client) Me(ctx context.Context) (User, error) {
	var out User
	err := c.do(ctx, http.MethodGet, "/users/me", nil, nil, &out, true)
	return out, err
}

// Workspace is one the person belongs to.
type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// Workspaces lists the person's workspaces.
func (c *Client) Workspaces(ctx context.Context) ([]Workspace, error) {
	var out []Workspace
	err := c.do(ctx, http.MethodGet, "/workspaces", nil, nil, &out, true)
	return out, err
}

// Vault is one vault, as listed.
type Vault struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SecretCount *int   `json:"secretCount,omitempty"`
	Access      string `json:"access"`
}

// Vaults lists the workspace's vaults, every page.
func (c *Client) Vaults(ctx context.Context) ([]Vault, error) {
	return allPages[Vault](ctx, c, "/vaults", nil)
}

// Secret is a secret's metadata, and its values when revealed.
type Secret struct {
	ID             string            `json:"id"`
	VaultID        string            `json:"vaultId"`
	Type           string            `json:"type"`
	Label          string            `json:"label"`
	Description    string            `json:"description"`
	Tags           []string          `json:"tags"`
	EnvironmentTag string            `json:"environmentTag"`
	Status         string            `json:"status"`
	UpdatedAt      string            `json:"updatedAt"`
	Fields         map[string]string `json:"fields,omitempty"`
	// CustomFields are the fields its people named (API 0.4), in order.
	CustomFields []CustomField `json:"customFields,omitempty"`
}

// CustomField is a field a secret's people named; Hidden ones are masked in
// the web app, which the CLI, printing only what it's asked for, ignores.
type CustomField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Hidden bool   `json:"hidden"`
}

// perPage is how many items one list request asks for: the API's most.
const perPage = 100

// allPages reads a paginated list to its end.
func allPages[T any](ctx context.Context, c *Client, path string, filter url.Values) ([]T, error) {
	var all []T
	for page := 1; ; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "perPage": {strconv.Itoa(perPage)}}
		for k, v := range filter {
			q[k] = v
		}
		var batch []T
		if err := c.do(ctx, http.MethodGet, path, q, nil, &batch, true); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < perPage {
			return all, nil
		}
	}
}

// Secrets lists a vault's live secrets (not expired or in the trash),
// every page.
func (c *Client) Secrets(ctx context.Context, vaultID string) ([]Secret, error) {
	return allPages[Secret](ctx, c, "/vaults/"+url.PathEscape(vaultID)+"/secrets", url.Values{"status": {"active"}})
}

// SetField gives one field of a secret a new value, and returns the version
// that has it. The other fields stay as they are.
func (c *Client) SetField(ctx context.Context, vaultID, secretID, field, value string) (int, error) {
	return c.write(ctx, http.MethodPatch, "/vaults/"+url.PathEscape(vaultID)+"/secrets/"+url.PathEscape(secretID),
		map[string]any{"setFields": map[string]string{field: value}})
}

// CreateSecret makes a secret with one field, and returns its version.
func (c *Client) CreateSecret(ctx context.Context, vaultID, kind, label, field, value string) (int, error) {
	return c.write(ctx, http.MethodPost, "/vaults/"+url.PathEscape(vaultID)+"/secrets",
		map[string]any{"type": kind, "label": label, "fields": map[string]string{field: value}})
}

func (c *Client) write(ctx context.Context, method, path string, body any) (version int, err error) {
	var out struct {
		Version int `json:"currentVersionNumber"`
	}
	err = c.do(ctx, method, path, nil, body, &out, true)
	return out.Version, err
}

// Reveal reads a secret's values: all of them, or with field, that one.
func (c *Client) Reveal(ctx context.Context, vaultID, secretID, field string) (Secret, error) {
	q := url.Values{"reveal": {"true"}}
	if field != "" {
		q = url.Values{"field": {field}}
	}
	var out Secret
	err := c.do(ctx, http.MethodGet, "/vaults/"+url.PathEscape(vaultID)+"/secrets/"+url.PathEscape(secretID), q, nil, &out, true)
	return out, err
}
