// Package cli is the vaultly command (Slice 8.2, ADR-066).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"

	"github.com/shravan-7/vaultly/apps/cli/internal/client"
	"github.com/shravan-7/vaultly/apps/cli/internal/store"
)

// Exit codes: 0 done, 1 failed, 2 misused. `vaultly run` exits with its
// command's code.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
	// exitInterrupted is the shell's code for a command stopped by ^C.
	exitInterrupted = 130
)

const usage = `vaultly: read and change Vaultly secrets from a terminal or a script.

Usage:
  vaultly login [--server URL]             sign in through the browser
  vaultly logout                           sign out and forget the session
  vaultly whoami                           who and where you are signed in
  vaultly workspaces [use NAME]            list workspaces, or pick the default
  vaultly list [VAULT]                     list vaults, or a vault's secrets
  vaultly get VAULT/SECRET [FIELD]         print a secret's values, or one field
  vaultly set VAULT/SECRET FIELD           change one field; the value is read from
                                           standard input, or asked for
  vaultly env VAULT                        print a vault's secrets as a .env file
  vaultly run --vault VAULT -- COMMAND...  run COMMAND with them in its environment

  env and run refuse variables that make programs run other code (PATH,
  LD_PRELOAD, NODE_OPTIONS, ...) unless given --allow-unsafe-env.
  set --create TYPE makes the secret if there's none by that name: password,
  api_key, env_file, ssh_key, db_credential or secure_note.
  vaultly version

Flags (any command):
  --json             machine-readable output
  --workspace NAME   the workspace to use (people; a token knows its own)
  --server URL       the Vaultly server (default: the one you signed in to)

Environment:
  VAULTLY_TOKEN      a service account token: used instead of a sign-in
  VAULTLY_SERVER     the server, as --server
  VAULTLY_WORKSPACE  the workspace, as --workspace
  VAULTLY_NO_KEYRING keep the session in a file, not the system keychain
`

// errUsage marks a misused command: exit 2.
var errUsage = errors.New("usage")

// App is one invocation's world, swappable in tests.
type App struct {
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	// ReadHidden reads a line from the terminal without showing it; nil when
	// standard input isn't one.
	ReadHidden func() (string, error)
	Getenv     func(string) string
	Store      *store.Store
	Version    string
	// OpenBrowser opens a URL; failures are only reported.
	OpenBrowser func(url string) error
	// Exec runs `vaultly run`'s command and returns its exit code.
	Exec  func(argv, env []string) (int, error)
	Sleep func(ctx context.Context, d time.Duration) error
	Now   func() time.Time
}

// options are the flags every command takes.
type options struct {
	json      bool
	workspace string
	server    string
}

// Run runs args (without the program name) and returns the exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(a.Stdout, usage)
		return exitOK
	}
	cmd, rest := args[0], args[1:]
	commands := map[string]func(context.Context, []string) error{
		"login":      a.login,
		"logout":     a.logout,
		"whoami":     a.whoami,
		"workspaces": a.workspaces,
		"list":       a.list,
		"ls":         a.list,
		"get":        a.get,
		"set":        a.set,
		"env":        a.env,
		"run":        a.run,
		"version":    a.version,
	}
	fn, ok := commands[cmd]
	if !ok {
		fmt.Fprintf(a.Stderr, "vaultly: unknown command %q\n\n%s", cmd, usage)
		return exitUsage
	}
	err := fn(ctx, rest)
	var exit exitCode
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &exit):
		return int(exit)
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		return exitUsage
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(a.Stderr, "vaultly: interrupted")
		return exitInterrupted
	default:
		fmt.Fprintf(a.Stderr, "vaultly: %s\n", clean(err.Error(), false))
		return exitError
	}
}

// exitCode is `vaultly run`'s command's exit code, passed through.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// flags returns a flag set with the common flags bound to o.
func (a *App) flags(name, synopsis string, o *options) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() { fmt.Fprintf(a.Stderr, "Usage: vaultly %s %s\n", name, synopsis) }
	fs.BoolVar(&o.json, "json", false, "machine-readable output")
	fs.StringVar(&o.workspace, "workspace", "", "the workspace to use")
	fs.StringVar(&o.server, "server", "", "the Vaultly server")
	return fs
}

// parse parses args, letting flags come after positional arguments too
// ("vaultly list Prod --json"). Everything from a "--" on is returned
// as is, "--" included, for vaultly run.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var tail []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, tail = args[:i], args[i:]
	}
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return append(positional, tail...), nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// userAgent says what this client is, for the session list.
func (a *App) userAgent() string {
	systems := map[string]string{"linux": "Linux", "darwin": "Mac OS X", "windows": "Windows"}
	system := systems[runtime.GOOS]
	if system == "" {
		system = runtime.GOOS
	}
	return fmt.Sprintf("vaultly-cli/%s (%s; %s)", a.Version, system, runtime.GOARCH)
}

// printJSON writes v as indented JSON.
func (a *App) printJSON(v any) error {
	enc := json.NewEncoder(a.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (a *App) version(_ context.Context, args []string) error {
	var o options
	fs := a.flags("version", "", &o)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if o.json {
		return a.printJSON(map[string]string{"version": a.Version, "os": runtime.GOOS, "arch": runtime.GOARCH})
	}
	fmt.Fprintf(a.Stdout, "vaultly %s (%s/%s)\n", a.Version, runtime.GOOS, runtime.GOARCH)
	return nil
}

// firstNonEmpty returns the first non-empty value.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// DefaultApp is the real world: the process's streams and environment.
func DefaultApp(version string) (*App, error) {
	st, err := store.Open("", os.Getenv("VAULTLY_NO_KEYRING") == "")
	if err != nil {
		return nil, err
	}
	var readHidden func() (string, error)
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		readHidden = func() (string, error) {
			b, readErr := term.ReadPassword(fd)
			return string(b), readErr
		}
	}
	return &App{
		Stdin: os.Stdin, ReadHidden: readHidden,
		Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv, Store: st, Version: version,
		OpenBrowser: openBrowser, Exec: execCommand,
		Sleep: func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		},
		Now: time.Now,
	}, nil
}

// newClient is a client for server, without credentials.
func (a *App) newClient(server string) (*client.Client, error) {
	return client.New(server, a.userAgent())
}

// clean makes text from the server or a vault safe to print for a person:
// control characters (escape sequences, carriage returns, newlines in a
// one-line field) become U+FFFD, so a label can't rewrite the terminal,
// its title or the clipboard; so do format characters (bidi overrides,
// zero-width ones) and the Unicode line and paragraph separators, so text
// can't be reordered or hidden. keepLines keeps \n and \t, for values.
func clean(s string, keepLines bool) string {
	return strings.Map(func(r rune) rune {
		if keepLines && (r == '\n' || r == '\t') {
			return r
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}
