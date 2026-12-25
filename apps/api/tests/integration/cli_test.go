//go:build integration

package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The vaultly CLI (Slice 8.2, ADR-066), built from apps/cli and run against
// this stack as a person and as a service account would.

var (
	cliOnce sync.Once
	cliPath string
	cliErr  error
)

// cliBinary builds the CLI once per run. A test that runs it checks, as it
// ends, that every route the CLI called is in openapi.yaml (Slice 8.4).
func cliBinary(t *testing.T) string {
	t.Helper()
	if _, checking := cliRouteChecks.LoadOrStore(t, true); !checking {
		t.Cleanup(func() { assertCLIRoutesDocumented(t) })
	}
	cliOnce.Do(func() {
		dir, err := os.MkdirTemp("", "vaultly-cli-*")
		if err != nil {
			cliErr = err
			return
		}
		cliPath = filepath.Join(dir, "vaultly")
		build := exec.CommandContext(context.Background(), "go", "build", "-ldflags", "-X main.version=0.0.0-it", "-o", cliPath, "./cmd/vaultly") //nolint:gosec // builds this repo's CLI into a temp dir
		build.Dir = filepath.Join("..", "..", "..", "cli")
		if out, buildErr := build.CombinedOutput(); buildErr != nil {
			cliErr = &buildError{out: string(out), err: buildErr}
		}
	})
	require.NoError(t, cliErr)
	return cliPath
}

// cliRouteChecks: the tests that have registered the route check.
var cliRouteChecks sync.Map

type buildError struct {
	out string
	err error
}

func (e *buildError) Error() string { return "building the CLI: " + e.err.Error() + "\n" + e.out }

// cliEnv is a clean environment for the CLI: its own config directory, no
// keychain, and nothing inherited that could change what it does.
func cliEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	home := t.TempDir()
	return append([]string{
		"HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"PATH=" + os.Getenv("PATH"), "VAULTLY_NO_KEYRING=1",
	}, extra...)
}

type cliResult struct {
	code           int
	stdout, stderr string
}

func runCLI(t *testing.T, env []string, args ...string) cliResult {
	t.Helper()
	return runCLIWith(t, env, "", args...)
}

// runCLIWith is runCLI with something on standard input.
func runCLIWith(t *testing.T, env []string, stdin string, args ...string) cliResult {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), cliBinary(t), args...) //nolint:gosec // the CLI just built, with the test's arguments
	cmd.Env, cmd.Stdin = env, strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok { //nolint:errorlint // Run returns *ExitError itself
		code = exitErr.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return cliResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// A job rotates one field of a secret, with a token that may write, and leaves
// the others alone.
func TestCLI_Set(t *testing.T) {
	e := newSAEnv(t, "member")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "db_credential", "label": "Prod DB", "fields": map[string]string{"host": "db.internal", "password": "old"},
		"customFields": []map[string]any{{"name": "Region", "value": "eu", "hidden": true}},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var vault string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT name FROM vaults WHERE id = $1`, e.vault).Scan(&vault))
	env := cliEnv(t, "VAULTLY_TOKEN="+e.token, "VAULTLY_SERVER="+app.server.URL)

	for field, value := range map[string]string{"password": "new", "Region": "us"} {
		out := runCLIWith(t, env, value+"\n", "set", vault+"/Prod DB", field)
		require.Equal(t, 0, out.code, out.stderr)
	}
	for field, want := range map[string]string{"password": "new", "Region": "us", "host": "db.internal"} {
		assert.Equal(t, want+"\n", runCLI(t, env, "get", vault+"/Prod DB", field).stdout, field)
	}
	assert.Contains(t, runCLIWith(t, env, "new", "set", vault+"/Prod DB", "password").stdout, "version 3", "the same value makes no version")
	out := runCLIWith(t, env, "x", "set", vault+"/Prod DB", "nope")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "no field by that name")

	out = runCLIWith(t, env, "sk_1", "set", vault+"/Mailer", "key", "--create", "api_key")
	require.Equal(t, 0, out.code, out.stderr)
	assert.Equal(t, "sk_1\n", runCLI(t, env, "get", vault+"/Mailer", "key").stdout)
}

// A change to some fields can't also replace them all.
func TestSecret_SetFieldsAlone(t *testing.T) {
	e := newSAEnv(t, "member")
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "api_key", "label": "K", "fields": map[string]string{"key": "a"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var made struct {
		ID string `json:"id"`
	}
	decodeData(t, res.body, &made)
	path := "/vaults/" + e.vault + "/secrets/" + made.ID
	for name, body := range map[string]map[string]any{
		"with fields":       {"setFields": map[string]string{"key": "b"}, "fields": map[string]string{"key": "c"}},
		"with customFields": {"setFields": map[string]string{"key": "b"}, "customFields": []any{}},
		"a required one":    {"setFields": map[string]string{"key": ""}},
		"none":              {"setFields": map[string]string{}},
	} {
		assert.Equal(t, http.StatusBadRequest, e.as(t, "owner", http.MethodPatch, path, body).statusCode, name)
	}
}

func TestCLI_ServiceAccountToken(t *testing.T) {
	e := newSAEnv(t, "reader")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "env_file", "label": "App env", "fields": map[string]string{"content": "LOG_LEVEL=debug\nGREETING='hello world'\n"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	env := cliEnv(t, "VAULTLY_TOKEN="+e.token, "VAULTLY_SERVER="+app.server.URL)

	out := runCLI(t, env, "list")
	require.Equal(t, 0, out.code, out.stderr)
	assert.Contains(t, out.stdout, "Staging")

	out = runCLI(t, env, "get", "Staging/staging db", "password")
	require.Equal(t, 0, out.code, out.stderr)
	assert.Equal(t, "hunter2-hunter2\n", out.stdout)

	out = runCLI(t, env, "env", "Staging")
	require.Equal(t, 0, out.code, out.stderr)
	assert.Equal(t, "GREETING='hello world'\nLOG_LEVEL=debug\nSTAGING_DB_PASSWORD=hunter2-hunter2\n", out.stdout)

	out = runCLI(t, env, "run", "--vault", "Staging", "--", "sh", "-c", `printf '%s|%s' "$STAGING_DB_PASSWORD" "${VAULTLY_TOKEN:-unset}"; exit 3`)
	assert.Equal(t, 3, out.code, "run passes the command's exit code on: %s", out.stderr)
	assert.Equal(t, "hunter2-hunter2|unset", out.stdout, "the secret is passed in; the token isn't")

	// Never granted: the API's refusal, in its words.
	out = runCLI(t, env, "list", "Production")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "vaultly: ")

	out = runCLI(t, cliEnv(t, "VAULTLY_TOKEN=vlt_"+strings.Repeat("A", 43), "VAULTLY_SERVER="+app.server.URL), "list")
	assert.Equal(t, 1, out.code)
}

// userCodePattern finds the code in login's instructions.
var userCodePattern = regexp.MustCompile(`\b[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}\b`)

func TestCLI_PersonSignsInThroughTheBrowser(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out a poll interval")
	}
	e := newAccessEnv(t)
	owner := e.people["owner"]
	env := cliEnv(t)
	called := cliRoutes.tap()

	login := exec.CommandContext(t.Context(), cliBinary(t), "login", "--server", app.server.URL, "--no-browser") //nolint:gosec // the CLI just built
	login.Env = env
	stderr, err := login.StderrPipe()
	require.NoError(t, err)
	var stdout bytes.Buffer
	login.Stdout = &stdout
	require.NoError(t, login.Start())

	// The person reads the code off the terminal and approves it.
	code := readUserCode(t, stderr)
	res := app.authed(t, owner.token, http.MethodGet, "/auth/device/"+code, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "Vaultly CLI")
	res = app.authed(t, owner.token, http.MethodPost, "/auth/device/"+code+"/approve", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	done := make(chan error, 1)
	go func() {
		_, _ = io.Copy(io.Discard, stderr)
		done <- login.Wait()
	}()
	select {
	case waitErr := <-done:
		require.NoError(t, waitErr, stdout.String())
	case <-time.After(30 * time.Second):
		t.Fatal("login didn't finish after approval")
	}
	assert.Contains(t, stdout.String(), "Signed in to")

	// The session file is the user's alone.
	info, err := os.Stat(filepath.Join(envValue(env, "XDG_CONFIG_HOME"), "vaultly", "session.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	out := runCLI(t, env, "whoami", "--json")
	require.Equal(t, 0, out.code, out.stderr)
	var who map[string]any
	require.NoError(t, json.Unmarshal([]byte(out.stdout), &who))
	assert.NotEmpty(t, who["email"])

	// Without its access token, the CLI refreshes the session first.
	sessionPath := filepath.Join(envValue(env, "XDG_CONFIG_HOME"), "vaultly", "session.json")
	raw, err := os.ReadFile(sessionPath) //nolint:gosec // the test's own session file
	require.NoError(t, err)
	var saved map[string]any
	require.NoError(t, json.Unmarshal(raw, &saved))
	require.NotEmpty(t, saved["accessToken"])
	delete(saved, "accessToken")
	raw, err = json.Marshal(saved)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(sessionPath, raw, 0o600))

	// The person's own access: the vaults they can open.
	out = runCLI(t, env, "get", "Production/Prod DB", "password")
	require.Equal(t, 0, out.code, out.stderr)
	assert.Equal(t, "hunter2-hunter2\n", out.stdout)

	// It's a session like any other: listed, and ended by logout.
	res = app.authed(t, owner.token, http.MethodGet, "/users/me/sessions", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "Vaultly CLI")

	out = runCLI(t, env, "logout")
	require.Equal(t, 0, out.code, out.stderr)

	// Every route the CLI has, called by this test and recorded (so the
	// check at the end of it has them all to check).
	assert.Subset(t, called(), []string{
		"POST /api/v1/auth/device", "POST /api/v1/auth/device/token", "POST /api/v1/auth/refresh",
		"POST /api/v1/auth/logout", "GET /api/v1/users/me", "GET /api/v1/workspaces", "GET /api/v1/vaults",
		"GET /api/v1/vaults/{id}/secrets", "GET /api/v1/vaults/{id}/secrets/{sid}",
	})
	out = runCLI(t, env, "list")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "not signed in")
}

func readUserCode(t *testing.T, r io.Reader) string {
	t.Helper()
	found := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			if m := userCodePattern.FindString(sc.Text()); m != "" {
				found <- m
				return
			}
		}
		close(found)
	}()
	select {
	case code, ok := <-found:
		require.True(t, ok, "login ended without showing a code")
		return code
	case <-time.After(15 * time.Second):
		t.Fatal("login didn't show a code")
		return ""
	}
}

func envValue(env []string, name string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v
		}
	}
	return ""
}
