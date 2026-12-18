package dotenv

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestUpperSnake(t *testing.T) {
	cases := map[string]string{
		"Prod DB":         "PROD_DB",
		"privateKey":      "PRIVATE_KEY",
		"stripe-api key":  "STRIPE_API_KEY",
		"  spaced  out  ": "SPACED_OUT",
		"AWS":             "AWS",
		"v2 token":        "V2_TOKEN",
		"username":        "USERNAME",
	}
	for in, want := range cases {
		if got := upperSnake(in); got != want {
			t.Errorf("upperSnake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVars(t *testing.T) {
	got, err := Vars([]Secret{
		{Label: "Prod DB", Type: "database", Fields: map[string]string{
			"host": "db.internal", "password": "p@ss", "notes": "rotate monthly", "environment": "production", "port": "",
		}},
		{Label: "Stripe", Type: "api_key", Fields: map[string]string{"key": "sk_live_1"}},
		{Label: "App env", Type: "env_file", Fields: map[string]string{"content": "LOG_LEVEL=debug\nexport FEATURE='on'\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PROD_DB_HOST": "db.internal", "PROD_DB_PASSWORD": "p@ss", "STRIPE_KEY": "sk_live_1",
		"LOG_LEVEL": "debug", "FEATURE": "on",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("Vars = %v, want %v", got, want)
	}
}

func TestVarsRefusesClashesAndBadNames(t *testing.T) {
	_, err := Vars([]Secret{
		{Label: "Stripe", Type: "api_key", Fields: map[string]string{"key": "a"}},
		{Label: "stripe", Type: "api_key", Fields: map[string]string{"key": "b"}},
	})
	if err == nil || !strings.Contains(err.Error(), "STRIPE_KEY") {
		t.Fatalf("a clash should name the variable, got %v", err)
	}
	_, err = Vars([]Secret{{Label: "1password", Type: "api_key", Fields: map[string]string{"key": "a"}}})
	if err == nil {
		t.Fatal("a name starting with a digit should be refused")
	}
	_, err = Vars([]Secret{{Label: "Bad env", Type: "env_file", Fields: map[string]string{"content": "not a line"}}})
	if err == nil || !strings.Contains(err.Error(), "Bad env") {
		t.Fatalf("a bad env file should name the secret, got %v", err)
	}
}

func TestParse(t *testing.T) {
	got, err := Parse(strings.Join([]string{
		"# comment",
		"",
		"BARE=hello world # trailing",
		"SINGLE='a \"literal\" $HOME'",
		`DOUBLE="line1\nline2 \"q\" \\ \$x"`,
		`MULTI="first`,
		`second"`,
		"export EXPORTED=yes",
		"EMPTY=",
		"HASH=a#b",
	}, "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"BARE": "hello world", "SINGLE": `a "literal" $HOME`, "DOUBLE": "line1\nline2 \"q\" \\ $x",
		"MULTI": "first\nsecond", "EXPORTED": "yes", "EMPTY": "", "HASH": "a#b",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("Parse = %#v, want %#v", got, want)
	}
	for _, bad := range []string{"NOEQUALS", "1X=a", "X='open", "X=\"open\nstill"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
}

func TestFormatRoundTrips(t *testing.T) {
	vars := map[string]string{
		"PLAIN":   "abc-1.2/3:4@5+6,7",
		"SPACE":   "has space",
		"EMPTY":   "",
		"QUOTE":   `it's "here"`,
		"NEWLINE": "a\nb\r\nc",
		"SHELL":   "$(rm -rf /) `x` \\ $HOME",
		"UNICODE": "héllo",
	}
	out := Format(vars)
	if !strings.HasPrefix(out, "EMPTY=''\nNEWLINE=") {
		t.Errorf("Format should sort by name, got:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.HasPrefix(line, "SHELL=") && line != `SHELL='$(rm -rf /) `+"`x`"+` \ $HOME'` {
			t.Errorf("a shell-special value should be single-quoted: %s", line)
		}
	}
	back, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(back, vars) {
		t.Fatalf("round trip = %#v, want %#v", back, vars)
	}
}

func TestDoubleQuotedEscapesShellExpansion(t *testing.T) {
	got := quote("it's $HOME and `x`\n")
	want := "\"it's \\$HOME and \\`x\\`\\n\""
	if got != want {
		t.Fatalf("quote = %s, want %s", got, want)
	}
}

func TestUnsafe(t *testing.T) {
	got := Unsafe(map[string]string{
		"LD_PRELOAD": "x", "dyld_insert_libraries": "x", "PATH": "x", "NODE_OPTIONS": "x",
		"GIT_SSH_COMMAND": "x", "VAULTLY_TOKEN": "x", "BASH_FUNC_ls%%": "x",
		"DATABASE_URL": "x", "PYTHONUNBUFFERED": "x", "LOG_PATH": "x",
		"HOME": "x", "XDG_CONFIG_HOME": "x", "https_proxy": "x", "npm_config_script_shell": "x", "KUBECONFIG": "x",
	})
	want := []string{
		"BASH_FUNC_ls%%", "GIT_SSH_COMMAND", "HOME", "KUBECONFIG", "LD_PRELOAD", "NODE_OPTIONS", "PATH",
		"VAULTLY_TOKEN", "XDG_CONFIG_HOME", "dyld_insert_libraries", "https_proxy", "npm_config_script_shell",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Unsafe = %v, want %v", got, want)
	}
}
