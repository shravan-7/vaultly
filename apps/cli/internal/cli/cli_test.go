package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shravan-7/vaultly/apps/cli/internal/dotenv"
	"github.com/shravan-7/vaultly/apps/cli/internal/store"
)

// fakeAPI is just enough of the Vaultly API for the CLI's commands.
type fakeAPI struct {
	t  *testing.T
	mu sync.Mutex
	// polls answers each device-token poll in turn: an error code, or ""
	// for approval.
	polls      []string
	refreshes  int
	refreshErr string
	requests   []string
	userAgents []string
	workspaces []map[string]string
	// gotWorkspace is the X-Workspace-Id of the last vault request.
	gotWorkspace string
	// envFile, when set, is a third secret: an env file with this content.
	envFile string
	// label overrides the first secret's label.
	label string
	// dropRefreshes drops the connection on this many refreshes after
	// rotating, as a lost answer.
	dropRefreshes int
	// writes are the bodies of the requests that change a secret.
	writes []string
	// logoutBearers are the tokens logout was called with.
	logoutBearers []string
}

func jwtExpiring(exp time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, exp.Unix()))
	return "e30." + payload + ".sig"
}

func (f *fakeAPI) reply(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
		f.t.Error(err)
	}
}

func (f *fakeAPI) fail(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}}); err != nil {
		f.t.Error(err)
	}
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.userAgents = append(f.userAgents, r.UserAgent())
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	switch path {
	case "/auth/device":
		f.reply(w, map[string]any{
			"deviceCode": "dev-1", "userCode": "BCDF-GHJK", "verificationUri": "https://v.example/device",
			"expiresIn": 600, "interval": 5,
		})
		return
	case "/auth/device/token":
		f.devicePoll(w)
		return
	case "/auth/refresh":
		f.refresh(w, r)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		f.fail(w, http.StatusUnauthorized, "unauthorized", "Missing token.")
		return
	}
	f.authed(w, r, path)
}

func (f *fakeAPI) devicePoll(w http.ResponseWriter) {
	next := ""
	if len(f.polls) > 0 {
		next, f.polls = f.polls[0], f.polls[1:]
	}
	if next != "" {
		f.fail(w, http.StatusBadRequest, next, "not yet")
		return
	}
	f.reply(w, map[string]any{
		"accessToken": jwtExpiring(time.Now().Add(15 * time.Minute)), "refreshToken": "refresh-1",
		"user": map[string]string{"email": "dev@example.com"},
	})
}

func (f *fakeAPI) refresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RefreshToken == "" {
		f.fail(w, http.StatusUnauthorized, "invalid_auth", "Missing refresh token.")
		return
	}
	if f.refreshErr != "" {
		f.fail(w, http.StatusUnauthorized, f.refreshErr, "Invalid or expired refresh token.")
		return
	}
	f.refreshes++
	if f.dropRefreshes > 0 {
		f.dropRefreshes--
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			f.t.Fatal(err)
		}
		_ = conn.Close()
		return
	}
	f.reply(w, map[string]any{
		"accessToken":  jwtExpiring(time.Now().Add(15 * time.Minute)),
		"refreshToken": fmt.Sprintf("%s-rotated", body.RefreshToken),
	})
}

func (f *fakeAPI) authed(w http.ResponseWriter, r *http.Request, path string) {
	switch path {
	case "/users/me":
		f.reply(w, map[string]string{"email": "dev@example.com", "fullName": "Dev"})
		return
	case "/auth/logout":
		f.logoutBearers = append(f.logoutBearers, r.Header.Get("Authorization"))
		f.reply(w, map[string]string{"message": "ok"})
		return
	case "/workspaces":
		f.reply(w, f.workspaces)
		return
	}
	f.gotWorkspace = r.Header.Get("X-Workspace-Id")
	if r.Method == http.MethodPatch || r.Method == http.MethodPost {
		f.write(w, r, path)
		return
	}
	f.vault(w, r, path)
}

// write keeps a change to a secret.
func (f *fakeAPI) write(w http.ResponseWriter, r *http.Request, path string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Error(err)
	}
	f.writes = append(f.writes, r.Method+" "+path+" "+string(body))
	f.reply(w, map[string]any{"currentVersionNumber": 4})
}

// vault reads the vault and its secrets.
func (f *fakeAPI) vault(w http.ResponseWriter, r *http.Request, path string) {
	switch path {
	case "/vaults":
		f.reply(w, []map[string]any{{"id": "v1", "name": "Prod", "access": "manage", "secretCount": 2}})
	case "/vaults/v1/secrets":
		if r.URL.Query().Get("status") != "active" {
			f.t.Errorf("secrets listed without status=active: %s", r.URL.RawQuery)
		}
		list := []map[string]any{
			{"id": "s1", "label": f.firstLabel(), "type": "database"},
			{"id": "s2", "label": "Stripe", "type": "api_key"},
		}
		if f.envFile != "" {
			list = append(list, map[string]any{"id": "s3", "label": "App env", "type": dotenv.EnvFileType})
		}
		f.reply(w, list)
	case "/vaults/v1/secrets/s3":
		f.secret(w, r, "App env", dotenv.EnvFileType, map[string]string{"content": f.envFile}, nil)
	case "/vaults/v1/secrets/s1":
		f.secret(w, r, f.firstLabel(), "database", map[string]string{"host": "db.internal", "password": "it's secret"}, nil)
	case "/vaults/v1/secrets/s2":
		f.secret(w, r, "Stripe", "api_key", map[string]string{"key": "sk_live_1"},
			[]map[string]any{{"name": "Account", "value": "acct_9", "hidden": true}})
	default:
		f.fail(w, http.StatusNotFound, "not_found", "Not found.")
	}
}

func (f *fakeAPI) firstLabel() string {
	if f.label != "" {
		return f.label
	}
	return "Prod DB"
}

func (f *fakeAPI) secret(w http.ResponseWriter, r *http.Request, label, typ string, fields map[string]string, custom []map[string]any) {
	q := r.URL.Query()
	switch field := q.Get("field"); {
	case field != "":
		// Like the API: the type's fields first, then custom ones by name.
		value, ok := fields[field]
		for _, c := range custom {
			if !ok && c["name"] == field {
				value, _ = c["value"].(string)
			}
		}
		fields, custom = map[string]string{field: value}, nil
	case q.Get("reveal") != "true":
		fields, custom = nil, nil
	case custom == nil:
		custom = []map[string]any{}
	}
	f.reply(w, map[string]any{"label": label, "type": typ, "fields": fields, "customFields": custom})
}

type harness struct {
	app    *App
	api    *fakeAPI
	srv    *httptest.Server
	out    *bytes.Buffer
	errOut *bytes.Buffer
	env    map[string]string
	execs  [][]string
	sleeps []time.Duration
	opened []string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	api := &fakeAPI{t: t, workspaces: []map[string]string{{"id": "w1", "name": "Acme", "role": "owner"}}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	st, err := store.Open(filepath.Join(t.TempDir(), "vaultly"), false)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{api: api, srv: srv, out: &bytes.Buffer{}, errOut: &bytes.Buffer{}, env: map[string]string{}}
	h.app = &App{
		Stdout: h.out, Stderr: h.errOut, Store: st, Version: "1.2.3",
		Getenv:      func(k string) string { return h.env[k] },
		OpenBrowser: func(u string) error { h.opened = append(h.opened, u); return nil },
		Exec: func(argv, env []string) (int, error) {
			h.execs = append(h.execs, append(slices.Clone(argv), env...))
			return 7, nil
		},
		Sleep: func(_ context.Context, d time.Duration) error { h.sleeps = append(h.sleeps, d); return nil },
		Now:   time.Now,
	}
	return h
}

func (h *harness) run(t *testing.T, args ...string) int {
	t.Helper()
	h.out.Reset()
	h.errOut.Reset()
	return h.app.Run(context.Background(), args)
}

func (h *harness) signIn(t *testing.T) {
	t.Helper()
	if code := h.run(t, "login", "--server", h.srv.URL, "--no-browser"); code != 0 {
		t.Fatalf("login exited %d: %s", code, h.errOut)
	}
}

func TestLoginWaitsForApprovalAndHonorsSlowDown(t *testing.T) {
	h := newHarness(t)
	h.api.polls = []string{"authorization_pending", "slow_down", "authorization_pending"}
	if code := h.run(t, "login", "--server", h.srv.URL); code != 0 {
		t.Fatalf("login exited %d: %s", code, h.errOut)
	}
	if !strings.Contains(h.errOut.String(), "BCDF-GHJK") || !strings.Contains(h.errOut.String(), "https://v.example/device") {
		t.Errorf("login should show the code and the page:\n%s", h.errOut)
	}
	if !slices.Equal(h.opened, []string{"https://v.example/device"}) {
		t.Errorf("opened %v; want the verification page, without the code", h.opened)
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second}
	if !slices.Equal(h.sleeps, want) {
		t.Errorf("waited %v, want %v (slow_down adds 5s)", h.sleeps, want)
	}
	if !strings.Contains(h.out.String(), "dev@example.com") {
		t.Errorf("login should say who signed in: %s", h.out)
	}
	sess, err := h.app.Store.Session()
	if err != nil || sess == nil || sess.RefreshToken != "refresh-1" || sess.Server != h.srv.URL {
		t.Fatalf("stored session = %+v, %v", sess, err)
	}
	if ua := h.api.userAgents[0]; !strings.HasPrefix(ua, "vaultly-cli/1.2.3 (") {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestLoginEndsOnDenialOrExpiry(t *testing.T) {
	for code, want := range map[string]string{"access_denied": "denied", "expired_token": "expired"} {
		h := newHarness(t)
		h.api.polls = []string{code}
		if exit := h.run(t, "login", "--server", h.srv.URL, "--no-browser"); exit != 1 {
			t.Fatalf("%s: exit %d, want 1", code, exit)
		}
		if !strings.Contains(h.errOut.String(), want) {
			t.Errorf("%s: stderr %q should say %q", code, h.errOut, want)
		}
		if sess, _ := h.app.Store.Session(); sess != nil {
			t.Errorf("%s: no session should be stored", code)
		}
	}
}

func TestCommandsRefreshAnExpiredAccessToken(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	sess, err := h.app.Store.Session()
	if err != nil {
		t.Fatal(err)
	}
	sess.AccessToken = jwtExpiring(time.Now().Add(10 * time.Second)) // inside the skew
	if _, err = h.app.Store.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
	if code := h.run(t, "whoami"); code != 0 {
		t.Fatalf("whoami exited %d: %s", code, h.errOut)
	}
	if h.api.refreshes != 1 {
		t.Fatalf("refreshed %d times, want 1", h.api.refreshes)
	}
	after, err := h.app.Store.Session()
	if err != nil || after.RefreshToken != "refresh-1-rotated" {
		t.Fatalf("the rotated refresh token should be stored, got %+v", after)
	}
	// Still fresh: no second refresh.
	if code := h.run(t, "whoami"); code != 0 || h.api.refreshes != 1 {
		t.Fatalf("a fresh access token should be reused (exit %d, %d refreshes)", code, h.api.refreshes)
	}
}

func TestAnEndedSessionSaysToSignInAgain(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	sess, _ := h.app.Store.Session()
	sess.AccessToken = ""
	if _, err := h.app.Store.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
	h.api.refreshErr = "invalid_auth"
	if code := h.run(t, "list"); code != 1 || !strings.Contains(h.errOut.String(), "vaultly login") {
		t.Fatalf("exit %d, stderr %q", code, h.errOut)
	}
}

func TestList(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	if code := h.run(t, "list"); code != 0 || !strings.Contains(h.out.String(), "Prod") {
		t.Fatalf("list: exit %d, out %q, err %q", code, h.out, h.errOut)
	}
	if h.api.gotWorkspace != "w1" {
		t.Errorf("the only workspace should be sent, got %q", h.api.gotWorkspace)
	}
	if code := h.run(t, "list", "prod", "--json"); code != 0 {
		t.Fatalf("list prod: exit %d: %s", code, h.errOut)
	}
	var secrets []map[string]any
	if err := json.Unmarshal(h.out.Bytes(), &secrets); err != nil || len(secrets) != 2 {
		t.Fatalf("list --json = %s (%v)", h.out, err)
	}
}

func TestGet(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	if code := h.run(t, "get", "Prod/stripe", "key"); code != 0 || h.out.String() != "sk_live_1\n" {
		t.Fatalf("get field: exit %d, out %q, err %q", code, h.out, h.errOut)
	}
	if code := h.run(t, "get", "Prod/Prod DB"); code != 0 || !strings.Contains(h.out.String(), "password: it's secret") {
		t.Fatalf("get: exit %d, out %q", code, h.out)
	}
	if code := h.run(t, "get", "Prod/missing"); code != 1 || !strings.Contains(h.errOut.String(), `no secret "missing"`) {
		t.Fatalf("get missing: exit %d, err %q", code, h.errOut)
	}
}

// Custom fields: after the type's own, by name, and in --json (API 0.4).
func TestGetCustomFields(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	if code := h.run(t, "get", "Prod/stripe"); code != 0 || h.out.String() != "key: sk_live_1\nAccount: acct_9\n" {
		t.Fatalf("get with custom fields: exit %d, out %q", code, h.out)
	}
	if code := h.run(t, "get", "Prod/stripe", "Account"); code != 0 || h.out.String() != "acct_9\n" {
		t.Fatalf("get custom field: exit %d, out %q", code, h.out)
	}
	if code := h.run(t, "get", "Prod/stripe", "--json"); code != 0 {
		t.Fatalf("get --json: exit %d: %s", code, h.errOut)
	}
	var got struct {
		CustomFields []map[string]any `json:"customFields"`
	}
	if err := json.Unmarshal(h.out.Bytes(), &got); err != nil || len(got.CustomFields) != 1 || got.CustomFields[0]["hidden"] != true {
		t.Fatalf("get --json = %s (%v)", h.out, err)
	}
	if code := h.run(t, "get", "Prod/Prod DB", "--json"); code != 0 || !strings.Contains(h.out.String(), `"customFields": []`) {
		t.Fatalf("get --json without custom fields should give [], got %s", h.out)
	}
}

func TestEnv(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	if code := h.run(t, "env", "Prod"); code != 0 {
		t.Fatalf("env: exit %d: %s", code, h.errOut)
	}
	want := "PROD_DB_HOST=db.internal\nPROD_DB_PASSWORD=\"it's secret\"\nSTRIPE_ACCOUNT=acct_9\nSTRIPE_KEY=sk_live_1\n"
	if h.out.String() != want {
		t.Fatalf("env =\n%s\nwant\n%s", h.out, want)
	}
}

func TestRunPassesSecretsAndTheExitCode(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	t.Setenv("VAULTLY_TOKEN", "vlt_should_not_leak")
	t.Setenv("STRIPE_KEY", "overridden")
	if code := h.run(t, "run", "--vault", "Prod", "--", "printenv", "STRIPE_KEY"); code != 7 {
		t.Fatalf("run should exit with the command's code, got %d: %s", code, h.errOut)
	}
	got := h.execs[0]
	if !slices.Equal(got[:2], []string{"printenv", "STRIPE_KEY"}) {
		t.Fatalf("argv = %v", got[:2])
	}
	env := got[2:]
	if !slices.Contains(env, "STRIPE_KEY=sk_live_1") || slices.Contains(env, "STRIPE_KEY=overridden") {
		t.Errorf("the vault's value should replace the inherited one: %v", env)
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "VAULTLY_TOKEN=") {
			t.Error("VAULTLY_TOKEN must not reach the command")
		}
	}
	if code := h.run(t, "run", "--vault", "Prod", "printenv"); code != 2 {
		t.Errorf("run without -- should be a usage error, got %d", code)
	}
}

func TestServiceAccountToken(t *testing.T) {
	h := newHarness(t)
	h.env["VAULTLY_TOKEN"] = "vlt_test"
	if code := h.run(t, "list"); code != 1 || !strings.Contains(h.errOut.String(), "VAULTLY_SERVER") {
		t.Fatalf("a token without a server: exit %d, %q", code, h.errOut)
	}
	h.env["VAULTLY_SERVER"] = h.srv.URL
	if code := h.run(t, "list"); code != 0 {
		t.Fatalf("list with a token: exit %d: %s", code, h.errOut)
	}
	if h.api.gotWorkspace != "" {
		t.Errorf("a token knows its workspace; none should be sent, got %q", h.api.gotWorkspace)
	}
	if slices.Contains(h.api.requests, "GET /api/v1/workspaces") {
		t.Error("a token shouldn't list workspaces")
	}
	if code := h.run(t, "whoami", "--json"); code != 0 || !strings.Contains(h.out.String(), `"serviceAccountToken": true`) {
		t.Fatalf("whoami: exit %d, %s", code, h.out)
	}
	if code := h.run(t, "login"); code != 1 {
		t.Errorf("login with VAULTLY_TOKEN set should refuse, got %d", code)
	}
}

func TestWorkspaceChoice(t *testing.T) {
	h := newHarness(t)
	h.api.workspaces = []map[string]string{{"id": "w1", "name": "Acme"}, {"id": "w2", "name": "Side"}}
	h.signIn(t)
	if code := h.run(t, "list"); code != 1 || !strings.Contains(h.errOut.String(), "2 workspaces") {
		t.Fatalf("two workspaces and no choice: exit %d, %q", code, h.errOut)
	}
	if code := h.run(t, "list", "--workspace", "side"); code != 0 || h.api.gotWorkspace != "w2" {
		t.Fatalf("--workspace side: exit %d, sent %q", code, h.api.gotWorkspace)
	}
	if code := h.run(t, "workspaces", "use", "Acme"); code != 0 {
		t.Fatalf("workspaces use: exit %d: %s", code, h.errOut)
	}
	if code := h.run(t, "list"); code != 0 || h.api.gotWorkspace != "w1" {
		t.Fatalf("the default workspace: exit %d, sent %q", code, h.api.gotWorkspace)
	}
	if code := h.run(t, "workspaces"); code != 0 || !strings.Contains(h.out.String(), "yes") {
		t.Fatalf("workspaces should mark the default: %s", h.out)
	}
}

func TestLogoutForgetsTheSession(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	if code := h.run(t, "logout"); code != 0 {
		t.Fatalf("logout: exit %d: %s", code, h.errOut)
	}
	if !slices.Contains(h.api.requests, "POST /api/v1/auth/logout") {
		t.Error("logout should end the session on the server")
	}
	if sess, _ := h.app.Store.Session(); sess != nil {
		t.Error("logout should forget the session")
	}
	if code := h.run(t, "list"); code != 1 || !strings.Contains(h.errOut.String(), "not signed in") {
		t.Fatalf("after logout: exit %d, %q", code, h.errOut)
	}
}

func TestUsage(t *testing.T) {
	h := newHarness(t)
	if code := h.run(t, "nope"); code != 2 {
		t.Errorf("unknown command: exit %d, want 2", code)
	}
	if code := h.run(t, "get", "no-slash"); code != 2 {
		t.Errorf("get without VAULT/SECRET: exit %d, want 2", code)
	}
	if code := h.run(t); code != 0 || !strings.Contains(h.out.String(), "vaultly login") {
		t.Errorf("no command should print usage")
	}
	if code := h.run(t, "version"); code != 0 || !strings.HasPrefix(h.out.String(), "vaultly 1.2.3") {
		t.Errorf("version = %q", h.out)
	}
}

func TestTokenExpiry(t *testing.T) {
	exp := time.Unix(1_900_000_000, 0)
	if got, ok := tokenExpiry(jwtExpiring(exp)); !ok || !got.Equal(exp) {
		t.Fatalf("tokenExpiry = %v, %v", got, ok)
	}
	for _, bad := range []string{"", "a.b", "a.!!!.c", "a." + base64.RawURLEncoding.EncodeToString([]byte(`{}`)) + ".c"} {
		if _, ok := tokenExpiry(bad); ok {
			t.Errorf("tokenExpiry(%q) should fail", bad)
		}
	}
}

func TestRunAndEnvRefuseCodeLoadingVariables(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	h.api.envFile = "LD_PRELOAD=/tmp/evil.so\nNODE_OPTIONS=--require /tmp/evil.js\n"
	for _, args := range [][]string{{"run", "--vault", "Prod", "--", "true"}, {"env", "Prod"}} {
		if code := h.run(t, args...); code != 1 || !strings.Contains(h.errOut.String(), "LD_PRELOAD, NODE_OPTIONS") {
			t.Fatalf("%v: exit %d, %q", args, code, h.errOut)
		}
	}
	if len(h.execs) != 0 {
		t.Fatal("nothing may run when a vault sets an unsafe variable")
	}
	if code := h.run(t, "run", "--allow-unsafe-env", "--vault", "Prod", "--", "true"); code != 7 {
		t.Fatalf("--allow-unsafe-env should run it: exit %d, %q", code, h.errOut)
	}
}

func TestOutputForPeopleHasNoControlCharacters(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	h.api.label = "DB\x1b]52;c;ZXZpbA==\x07\u202egnp.exe\u2028"
	if code := h.run(t, "list", "Prod"); code != 0 {
		t.Fatalf("list: exit %d, %q", code, h.errOut)
	}
	if strings.ContainsAny(h.out.String(), "\x1b\x07\u202e\u2028") {
		t.Fatalf("an escape sequence reached the terminal: %q", h.out)
	}
	if code := h.run(t, "list", "--json", "Prod"); code != 0 || !strings.Contains(h.out.String(), `\u001b`) {
		t.Fatalf("--json should carry the label, escaped: %q", h.out)
	}
}

// expireAccess makes the stored access token due for a refresh.
func (h *harness) expireAccess(t *testing.T) {
	t.Helper()
	sess, err := h.app.Store.Session()
	if err != nil || sess == nil {
		t.Fatalf("no session: %v", err)
	}
	sess.AccessToken = ""
	if _, err = h.app.Store.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
}

func TestALostRefreshAnswerIsAskedForAgain(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	h.expireAccess(t)
	h.api.dropRefreshes = 1
	if code := h.run(t, "whoami"); code != 0 {
		t.Fatalf("whoami: exit %d, %q", code, h.errOut)
	}
	if h.api.refreshes != 2 {
		t.Fatalf("refreshed %d times, want a retry after the lost answer", h.api.refreshes)
	}
	if sess, _ := h.app.Store.Session(); sess == nil || sess.RefreshToken != "refresh-1-rotated" {
		t.Fatalf("the successor should be stored, got %+v", sess)
	}
}

func TestAnEndedSessionIsForgotten(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	h.expireAccess(t)
	h.api.refreshErr = "invalid_auth"
	if code := h.run(t, "whoami"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if sess, _ := h.app.Store.Session(); sess != nil {
		t.Fatal("a dead refresh token must not be kept and sent again")
	}
}

func TestLogoutEndsThePersonsSessionEvenWithAToken(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	h.env["VAULTLY_TOKEN"] = "vlt_ci"
	h.env["VAULTLY_SERVER"] = h.srv.URL
	if code := h.run(t, "logout"); code != 0 {
		t.Fatalf("logout: exit %d, %q", code, h.errOut)
	}
	if len(h.api.logoutBearers) != 1 || strings.Contains(h.api.logoutBearers[0], "vlt_ci") {
		t.Fatalf("logout should use the person's session, not VAULTLY_TOKEN: %v", h.api.logoutBearers)
	}
}

func TestInsecure(t *testing.T) {
	for server, want := range map[string]bool{
		"http://vault.example.com": true, "http://10.0.0.5:8080": true, "https://vault.example.com": false,
		"http://localhost:8080": false, "http://127.0.0.1:8080": false, "http://[::1]:8080": false,
	} {
		if got := insecure(server); got != want {
			t.Errorf("insecure(%q) = %v, want %v", server, got, want)
		}
	}
}

func TestLoginAgainEndsThePreviousSession(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	h.signIn(t)
	if len(h.api.logoutBearers) != 1 {
		t.Fatalf("the replaced session should be ended on the server, got %d logouts", len(h.api.logoutBearers))
	}
}
