package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxValue is more than the API takes for a field.
const maxValue = 1 << 20

// setJSON is set's --json output. Never the value.
type setJSON struct {
	Vault   string `json:"vault"`
	Secret  string `json:"secret"`
	Field   string `json:"field"`
	Version int    `json:"version"`
	Created bool   `json:"created"`
}

// set changes one field of a secret, or with --create makes the secret. The
// value never comes from the arguments, which other programs and the shell's
// history can see.
func (a *App) set(ctx context.Context, args []string) error {
	var o options
	var create string
	fs := a.flags("set", "VAULT/SECRET FIELD [--create TYPE] < value", &o)
	fs.StringVar(&create, "create", "", "make the secret, of this type, if there's none by that name")
	rest, err := parse(fs, args)
	if err != nil || len(rest) != 2 || rest[1] == "" {
		fs.Usage()
		return errUsage
	}
	vaultName, secretName, ok := splitSecret(rest[0])
	if !ok {
		fs.Usage()
		return errUsage
	}
	s, err := a.authed(ctx, &o, true)
	if err != nil {
		return err
	}
	v, sec, err := a.findSecret(ctx, s, vaultName, secretName)
	creating := create != "" && errors.Is(err, errNoSecret)
	if err != nil && !creating {
		return err
	}
	value, err := a.readValue(rest[1])
	if err != nil {
		return err
	}
	out := setJSON{Vault: v.Name, Secret: sec.Label, Field: rest[1], Created: creating}
	if creating {
		out.Secret = secretName
		out.Version, err = s.CreateSecret(ctx, v.ID, create, secretName, rest[1], value)
	} else {
		out.Version, err = s.SetField(ctx, v.ID, sec.ID, rest[1], value)
	}
	if err != nil {
		return err
	}
	return a.printSet(&out, o.json)
}

func (a *App) printSet(out *setJSON, asJSON bool) error {
	if asJSON {
		return a.printJSON(out)
	}
	done := "Set"
	if out.Created {
		done = "Created the secret with"
	}
	fmt.Fprintf(a.Stdout, "%s %s: %s/%s is at version %d.\n", done, clean(out.Field, false), clean(out.Vault, false), clean(out.Secret, false), out.Version)
	return nil
}

// splitSecret splits VAULT/SECRET.
func splitSecret(arg string) (vault, secret string, ok bool) {
	vault, secret, ok = strings.Cut(arg, "/")
	return vault, secret, ok && vault != "" && secret != ""
}

// readValue reads the new value: typed unseen at a terminal, or everything on
// standard input without its last line break, which `vaultly get` puts back.
// An empty one is refused: it's what a failed command before the pipe leaves.
func (a *App) readValue(field string) (string, error) {
	var value string
	if a.ReadHidden != nil {
		fmt.Fprintf(a.Stderr, "New value of %s (not shown): ", clean(field, false))
		typed, err := a.ReadHidden()
		fmt.Fprintln(a.Stderr)
		if err != nil {
			return "", err
		}
		value = typed
	} else {
		b, err := io.ReadAll(io.LimitReader(a.Stdin, maxValue+1))
		if err != nil {
			return "", err
		}
		if len(b) > maxValue {
			return "", errors.New("the value is too long")
		}
		value = strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	}
	if strings.TrimSpace(value) == "" {
		return "", errors.New("the value is empty: nothing was changed")
	}
	return value, nil
}
