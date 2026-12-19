//go:build integration

package integration

import (
	"bytes"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// The GitHub Action (Slice 8.3, ADR-067), run as the runner runs a
// JavaScript action: its inputs, with action.yml's defaults, as INPUT_*
// variables, and files for GITHUB_ENV and GITHUB_OUTPUT. It uses the CLI
// built from this repository, against this stack, with a service token.

var actionDir = filepath.Join("..", "..", "..", "..", "actions", "secrets")

type actionRun struct {
	code           int
	stdout         string
	env, output    map[string]string
	envRaw, outRaw string
}

// runAction runs the action with inputs over action.yml's defaults.
func runAction(t *testing.T, inputs map[string]string) actionRun {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is needed to test the action")
		}
		t.Skip("node isn't installed")
	}
	raw, err := os.ReadFile(filepath.Join(actionDir, "action.yml")) //nolint:gosec // this repository's action
	require.NoError(t, err)
	var meta struct {
		Inputs map[string]struct {
			Default string `yaml:"default"`
		} `yaml:"inputs"`
		Runs struct {
			Main string `yaml:"main"`
		} `yaml:"runs"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &meta))
	values := map[string]string{}
	for name, in := range meta.Inputs {
		values[name] = in.Default
	}
	for name := range inputs {
		_, declared := meta.Inputs[name]
		require.True(t, declared, "input %q isn't in action.yml", name)
	}
	maps.Copy(values, inputs)

	dir := t.TempDir()
	envFile, outFile := filepath.Join(dir, "env"), filepath.Join(dir, "output")
	require.NoError(t, os.WriteFile(envFile, nil, 0o600))
	require.NoError(t, os.WriteFile(outFile, nil, 0o600))
	// No HOME: the CLI must work with a token and nowhere to keep files.
	env := make([]string, 0, 4+len(values))
	env = append(env,
		"PATH="+os.Getenv("PATH"), "RUNNER_TEMP="+dir,
		"GITHUB_ENV="+envFile, "GITHUB_OUTPUT="+outFile,
	)
	for name, v := range values {
		env = append(env, "INPUT_"+strings.ToUpper(strings.ReplaceAll(name, " ", "_"))+"="+v)
	}
	cmd := exec.CommandContext(t.Context(), node, filepath.Join(actionDir, meta.Runs.Main)) //nolint:gosec // this repository's action
	cmd.Env = env
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stdout
	err = cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok { //nolint:errorlint // Run returns *ExitError itself
		code = exitErr.ExitCode()
	} else {
		require.NoError(t, err)
	}
	envRaw, err := os.ReadFile(envFile) //nolint:gosec // the test's own temp file
	require.NoError(t, err)
	outRaw, err := os.ReadFile(outFile) //nolint:gosec // the test's own temp file
	require.NoError(t, err)
	return actionRun{
		code: code, stdout: stdout.String(),
		env: parseFileCommand(t, string(envRaw)), output: parseFileCommand(t, string(outRaw)),
		envRaw: string(envRaw), outRaw: string(outRaw),
	}
}

// parseFileCommand reads NAME<<DELIMITER entries, as the runner does.
func parseFileCommand(t *testing.T, raw string) map[string]string {
	t.Helper()
	out := map[string]string{}
	lines := strings.Split(raw, "\n")
	for i := 0; i < len(lines); i++ {
		if lines[i] == "" {
			continue
		}
		name, delimiter, ok := strings.Cut(lines[i], "<<")
		require.True(t, ok, "not a multi-line entry: %q", lines[i])
		var value []string
		for i++; i < len(lines) && lines[i] != delimiter; i++ {
			value = append(value, lines[i])
		}
		require.Less(t, i, len(lines), "unterminated %s", name)
		out[name] = strings.Join(value, "\n")
	}
	return out
}

func TestAction_LoadsMaskedSecrets(t *testing.T) {
	e := newSAEnv(t, "reader")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "env_file", "label": "Deploy env",
		"fields": map[string]string{"content": "REGION=eu-west-1\nDEPLOY_KEY='-----BEGIN KEY-----\nc2VjcmV0\n-----END KEY-----'\n"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))

	run := runAction(t, map[string]string{
		"server":   app.server.URL,
		"token":    e.token,
		"secrets":  "DB_PASSWORD=Staging/staging db/password\n# a comment\n",
		"vaults":   "Staging",
		"cli-path": cliBinary(t),
	})
	require.Equal(t, 0, run.code, run.stdout)

	key := "-----BEGIN KEY-----\nc2VjcmV0\n-----END KEY-----"
	want := map[string]string{
		"DB_PASSWORD": "hunter2-hunter2", "STAGING_DB_PASSWORD": "hunter2-hunter2",
		"REGION": "eu-west-1", "DEPLOY_KEY": key,
	}
	assert.Equal(t, want, run.env, "exported to the job's environment")
	assert.Equal(t, "DEPLOY_KEY,REGION,STAGING_DB_PASSWORD,DB_PASSWORD", run.output["names"])
	delete(run.output, "names")
	assert.Equal(t, want, run.output, "and set as outputs")

	// Every value, and each line of a multi-line one, is masked before the
	// action prints anything else; the token too.
	masks := map[string]bool{}
	for _, line := range strings.Split(run.stdout, "\n") {
		if v, ok := strings.CutPrefix(line, "::add-mask::"); ok {
			masks[v] = true
		}
	}
	for _, v := range []string{e.token, "hunter2-hunter2", "eu-west-1", "-----BEGIN KEY-----", "c2VjcmV0", "-----END KEY-----"} {
		assert.True(t, masks[v], "%q should be masked", v)
	}
	loaded := strings.Index(run.stdout, "Loaded 4 secrets")
	require.GreaterOrEqual(t, loaded, 0, run.stdout)
	assert.Greater(t, loaded, strings.LastIndex(run.stdout, "::add-mask::"), "masks come first")
	assert.NotContains(t, run.stdout[loaded:], "hunter2", "values are never printed")
	assert.NotContains(t, run.envRaw+run.outRaw, e.token, "the token isn't exported")
}

func TestAction_OutputsOnlyAndErrors(t *testing.T) {
	e := newSAEnv(t, "reader")
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.sa, nil)
	base := map[string]string{"server": app.server.URL, "token": e.token, "cli-path": cliBinary(t)}
	with := func(extra map[string]string) map[string]string {
		m := maps.Clone(base)
		maps.Copy(m, extra)
		return m
	}

	run := runAction(t, with(map[string]string{"secrets": "PW=Staging/Staging DB/password", "export-env": "false"}))
	require.Equal(t, 0, run.code, run.stdout)
	assert.Equal(t, map[string]string{"PW": "hunter2-hunter2", "names": "PW"}, run.output)
	assert.Empty(t, run.env, "export-env: false leaves the environment alone")

	// The API's refusal, in its words, as a workflow error.
	run = runAction(t, with(map[string]string{"secrets": "PW=Production/Prod DB/password"}))
	assert.Equal(t, 1, run.code)
	assert.Contains(t, run.stdout, "::error::")
	assert.Empty(t, run.env)

	run = runAction(t, with(map[string]string{"secrets": "PW=Staging/Staging DB/nope"}))
	assert.Equal(t, 1, run.code, run.stdout)
	assert.Contains(t, run.stdout, "::error::")

	run = runAction(t, with(map[string]string{"secrets": "not a mapping"}))
	assert.Equal(t, 1, run.code)
	assert.Contains(t, run.stdout, "NAME=VAULT/SECRET/FIELD")

	run = runAction(t, with(map[string]string{"token": "vlt_" + strings.Repeat("A", 43), "secrets": "PW=Staging/Staging DB/password"}))
	assert.Equal(t, 1, run.code, "a bad token fails the step")
}
