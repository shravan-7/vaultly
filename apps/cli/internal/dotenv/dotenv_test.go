package dotenv

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	got, skipped, err := Vars([]Secret{
		{Label: "Prod DB", Type: "database", Fields: map[string]string{
			"host": "db.internal", "password": "p@ss", "notes": "rotate monthly", "environment": "production", "port": "",
		}},
		{Label: "Stripe", Type: "api_key", Fields: map[string]string{"key": "sk_live_1"}},
		{
			Label: "App env", Type: EnvFileType, Fields: map[string]string{"content": "LOG_LEVEL=debug\nexport FEATURE='on'\n"},
			Custom: []Field{{Name: "Region", Value: "eu-west-1"}},
		},
		{
			Label: "Mail", Type: "api_key", Fields: map[string]string{"key": "mk_1"},
			Custom: []Field{
				{Name: "Sender domain", Value: "mail.test"},
				{Name: "Notes", Value: "kept"},
				{Name: "Empty", Value: ""},
				// Skipped, not fatal: no valid name, nothing usable, or the
				// variable another field of this secret already gives.
				{Name: "Código", Value: "x"},
				{Name: "***", Value: "x"},
				{Name: "sender_domain", Value: "x"},
			},
		},
		{
			Label: "Office safe", Type: SecureNoteType, Fields: map[string]string{"content": "behind the painting"},
			Custom: []Field{{Name: "Combination", Value: "12-34"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PROD_DB_HOST": "db.internal", "PROD_DB_PASSWORD": "p@ss", "STRIPE_KEY": "sk_live_1",
		"LOG_LEVEL": "debug", "FEATURE": "on", "APP_ENV_REGION": "eu-west-1",
		// A custom field named Notes is a value someone chose to add; secure
		// notes give nothing.
		"MAIL_KEY": "mk_1", "MAIL_SENDER_DOMAIN": "mail.test", "MAIL_NOTES": "kept",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("Vars = %v, want %v", got, want)
	}
	wantSkipped := []string{`"Mail" field "Código"`, `"Mail" field "***"`, `"Mail" field "sender_domain"`}
	if !slices.Equal(skipped, wantSkipped) {
		t.Fatalf("skipped = %q, want %q", skipped, wantSkipped)
	}
}

func TestVarsRefusesClashesAndBadNames(t *testing.T) {
	_, _, err := Vars([]Secret{
		{Label: "Stripe", Type: "api_key", Fields: map[string]string{"key": "a"}},
		{Label: "stripe", Type: "api_key", Fields: map[string]string{"key": "b"}},
	})
	if err == nil || !strings.Contains(err.Error(), "STRIPE_KEY") {
		t.Fatalf("a clash should name the variable, got %v", err)
	}
	_, _, err = Vars([]Secret{{Label: "1password", Type: "api_key", Fields: map[string]string{"key": "a"}}})
	if err == nil {
		t.Fatal("a name starting with a digit should be refused")
	}
	_, _, err = Vars([]Secret{{Label: "Bad env", Type: EnvFileType, Fields: map[string]string{"content": "not a line"}}})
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
	want := "\"it's \\$HOME and \\`x\\`\n\""
	if got != want {
		t.Fatalf("quote = %s, want %s", got, want)
	}
}

func TestParseMultiLineValues(t *testing.T) {
	got, err := Parse("KEY='-----BEGIN KEY-----\nabc  \n-----END KEY-----'\nPAD=\"first  \nsecond\"\nNEXT=1\n")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"KEY": "-----BEGIN KEY-----\nabc  \n-----END KEY-----", "PAD": "first  \nsecond", "NEXT": "1"}
	if !maps.Equal(got, want) {
		t.Fatalf("Parse = %#v, want %#v", got, want)
	}
}

// A shell sourcing vaultly env's output gets the values exactly, newlines
// included, and expands nothing.
func TestFormatReadsBackInAShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sh")
	}
	vars := map[string]string{
		"PEM":    "-----BEGIN KEY-----\nabc\n-----END KEY-----",
		"QUOTED": "it's \"$HOME\" `id` \\ $(id)\nline two",
		"SPACE":  "  padded  ",
	}
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(Format(vars)), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, want := range vars {
		out, err := exec.CommandContext(t.Context(), "sh", "-c", `. "$1"; eval "printf %s \"\$$2\""`, "sh", path, name).Output() //nolint:gosec // sh with the test's own file and names
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != want {
			t.Errorf("%s through sh = %q, want %q", name, out, want)
		}
	}
}

func TestUnsafe(t *testing.T) {
	unsafe := []string{
		"BASH_FUNC_ls%%", "CC", "CGO_LDFLAGS", "GIT_SSH_COMMAND", "GOAUTH", "HOME", "KUBECONFIG", "LD_PRELOAD", "NODE_EXTRA_CA_CERTS", "NODE_OPTIONS",
		"NODE_TLS_REJECT_UNAUTHORIZED", "PATH", "SSLKEYLOGFILE", "VAULTLY_TOKEN", "XDG_CONFIG_HOME", "dyld_insert_libraries", "https_proxy", "npm_config_script_shell",
	}
	vars := map[string]string{"DATABASE_URL": "x", "PYTHONUNBUFFERED": "x", "LOG_PATH": "x", "GOOGLE_APPLICATION_CREDENTIALS": "x", "CCACHE_DIR_NAME_X": "x"}
	for _, name := range unsafe {
		vars[name] = "x"
	}
	if got := Unsafe(vars); !slices.Equal(got, unsafe) {
		t.Fatalf("Unsafe = %v, want %v", got, unsafe)
	}
}
