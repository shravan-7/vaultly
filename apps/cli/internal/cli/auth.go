package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shravan-7/vaultly/cli/internal/client"
	"github.com/shravan-7/vaultly/cli/internal/store"
)

// errNotSignedIn is the advice when there is nothing to authenticate with.
var errNotSignedIn = errors.New("not signed in: run vaultly login, or set VAULTLY_TOKEN to a service account token")

// session is an authenticated client and who it's for.
type session struct {
	*client.Client
	server string
	// token is true for VAULTLY_TOKEN, false for a person's sign-in.
	token bool
	email string
}

// authed returns a client that authenticates, and for a person, has a
// workspace chosen (unless needWorkspace is false).
func (a *App) authed(ctx context.Context, o *options, needWorkspace bool) (*session, error) {
	cfg, err := a.Store.Config()
	if err != nil {
		return nil, fmt.Errorf("reading settings: %w", err)
	}
	if token := strings.TrimSpace(a.Getenv("VAULTLY_TOKEN")); token != "" {
		server := firstNonEmpty(o.server, a.Getenv("VAULTLY_SERVER"), cfg.Server)
		if server == "" {
			return nil, errors.New("VAULTLY_TOKEN is set but no server: set VAULTLY_SERVER or pass --server")
		}
		c, clientErr := a.newClient(server)
		if clientErr != nil {
			return nil, clientErr
		}
		c.Bearer = func(context.Context) (string, error) { return token, nil }
		// A token belongs to one workspace; only an explicit choice is sent
		// (a mismatch is refused, not ignored).
		c.Workspace = firstNonEmpty(o.workspace, a.Getenv("VAULTLY_WORKSPACE"))
		return &session{Client: c, server: server, token: true}, nil
	}

	sess, err := a.Store.Session()
	if err != nil {
		return nil, fmt.Errorf("reading the session: %w", err)
	}
	if sess == nil {
		return nil, errNotSignedIn
	}
	if o.server != "" && strings.TrimRight(o.server, "/") != strings.TrimRight(sess.Server, "/") {
		return nil, fmt.Errorf("signed in to %s, not %s: run vaultly login --server %s", sess.Server, o.server, o.server)
	}
	c, err := a.newClient(sess.Server)
	if err != nil {
		return nil, err
	}
	c.Bearer = a.personBearer(c, sess)
	s := &session{Client: c, server: sess.Server, email: sess.Email}
	if needWorkspace {
		if c.Workspace, err = a.pickWorkspace(ctx, c, firstNonEmpty(o.workspace, a.Getenv("VAULTLY_WORKSPACE"), cfg.Workspace)); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// accessSkew refreshes an access token this long before it expires.
const accessSkew = 30 * time.Second

// personBearer returns the stored access token while it lasts, else
// rotates the refresh token for a new pair and stores it.
func (a *App) personBearer(c *client.Client, sess *store.Session) func(context.Context) (string, error) {
	var cached string
	return func(ctx context.Context) (string, error) {
		if cached == "" {
			token, err := a.freshAccess(ctx, c, sess)
			if err != nil {
				return "", err
			}
			cached = token
		}
		return cached, nil
	}
}

// supersededRetries is how often a refresh another vaultly beat us to is
// retried with what it stored.
const supersededRetries = 3

func (a *App) freshAccess(ctx context.Context, c *client.Client, sess *store.Session) (string, error) {
	for attempt := 0; ; attempt++ {
		if a.lasts(sess.AccessToken) {
			return sess.AccessToken, nil
		}
		r, err := c.Refresh(ctx, sess.RefreshToken)
		switch {
		case err == nil:
			sess.RefreshToken, sess.AccessToken = r.RefreshToken, r.AccessToken
			if _, saveErr := a.Store.SaveSession(sess); saveErr != nil {
				return "", fmt.Errorf("saving the session: %w", saveErr)
			}
			return r.AccessToken, nil
		case client.IsCode(err, "refresh_superseded") && attempt < supersededRetries:
			// Another vaultly just rotated it: use what it stored.
			if reloadErr := a.reload(ctx, sess); reloadErr != nil {
				return "", reloadErr
			}
		case client.IsCode(err, "invalid_auth"), client.IsCode(err, "unauthorized"):
			return "", errors.New("your session ended (signed out, expired or revoked): run vaultly login")
		default:
			return "", err
		}
	}
}

// lasts reports whether an access token is good for a while yet.
func (a *App) lasts(access string) bool {
	exp, ok := tokenExpiry(access)
	return ok && a.Now().Add(accessSkew).Before(exp)
}

// reload waits a moment, then replaces sess with the stored session.
func (a *App) reload(ctx context.Context, sess *store.Session) error {
	if err := a.Sleep(ctx, 200*time.Millisecond); err != nil {
		return err
	}
	latest, err := a.Store.Session()
	if err != nil || latest == nil {
		return errNotSignedIn
	}
	*sess = *latest
	return nil
}

// tokenExpiry reads a JWT's exp without verifying it: only to decide
// whether to refresh, never to trust anything.
func tokenExpiry(jwt string) (time.Time, bool) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Exp == 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}

// pickWorkspace resolves the chosen workspace (an id or a name) to an id;
// with no choice, the person's only workspace.
func (a *App) pickWorkspace(ctx context.Context, c *client.Client, choice string) (string, error) {
	all, err := c.Workspaces(ctx)
	if err != nil {
		return "", err
	}
	if choice == "" {
		switch len(all) {
		case 0:
			return "", errors.New("you don't belong to a workspace yet")
		case 1:
			return all[0].ID, nil
		default:
			return "", fmt.Errorf("you're in %d workspaces: pick one with --workspace NAME or vaultly workspaces use NAME", len(all))
		}
	}
	w, err := matchWorkspace(all, choice)
	if err != nil {
		return "", err
	}
	return w.ID, nil
}

func matchWorkspace(all []client.Workspace, choice string) (client.Workspace, error) {
	var found []client.Workspace
	for i := range all {
		if all[i].ID == choice || strings.EqualFold(all[i].Name, choice) {
			found = append(found, all[i])
		}
	}
	switch len(found) {
	case 0:
		return client.Workspace{}, fmt.Errorf("no workspace %q: vaultly workspaces lists yours", choice)
	case 1:
		return found[0], nil
	default:
		return client.Workspace{}, fmt.Errorf("%d workspaces are called %q: use its id", len(found), choice)
	}
}
