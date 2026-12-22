package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/keyprovider"
)

var (
	errSealKeyUsage = errors.New("usage: seal-key -id N -provider awskms|gcpkms|vault -key NAME")
	errKeyIDInUse   = errors.New("that id is already a master key's: choose another")
)

// sealKey runs `migrate seal-key`: make a random master key that only a key
// provider can open, and print its VAULT_MASTER_KEYS entry. It changes
// nothing; the operator adds the entry and runs rotate-keys (ADR-081).
//
// Environment: the provider's settings (ENV_VARS.md §3.5), and the master key
// settings, to refuse an id that's taken.
func sealKey(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return runSealKey(ctx, args, keyprovider.FromEnv(), os.Stdout, os.Stderr)
}

func runSealKey(ctx context.Context, args []string, providers keyprovider.Providers, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("seal-key", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.Int("id", 0, "the new key's id: a number no other master key has had")
	provider := fs.String("provider", "", "awskms, gcpkms or vault")
	name := fs.String("key", "", "the provider's key: an AWS key ARN, a Google key's resource name, or Vault's MOUNT/KEY")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 || *provider == "" || *name == "" || *id < 1 || *id > crypto.MaxKeyID {
		return errSealKeyUsage
	}
	if idInUse(*id) {
		return errKeyIDInUse
	}
	ctx, cancel := context.WithTimeout(ctx, keyprovider.Timeout)
	defer cancel()
	entry, err := keyprovider.NewSealedKey(ctx, providers, crypto.KeyID(*id), *provider, *name)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(stdout, entry); err != nil {
		return fmt.Errorf("write the entry: %w", err)
	}
	_, err = fmt.Fprintf(stderr, "seal-key: add the line above to VAULT_MASTER_KEYS (after a comma, if it has entries), set VAULT_MASTER_KEY_ID=%d,\n"+
		"restart the API and worker, then run rotate-keys. Keep a copy of the entry with your backups:\n"+
		"they need it, and the provider's key, to be read.\n", *id)
	if err != nil {
		return fmt.Errorf("write the instructions: %w", err)
	}
	return nil
}

// idInUse looks at the settings as text: it shouldn't need the other keys'
// providers to answer.
func idInUse(id int) bool {
	if id == int(crypto.LegacyKeyID) && os.Getenv("VAULT_MASTER_KEY") != "" {
		return true
	}
	for entry := range strings.SplitSeq(os.Getenv("VAULT_MASTER_KEYS"), ",") {
		idText, _, _ := strings.Cut(strings.TrimSpace(entry), ":")
		if n, err := strconv.Atoi(strings.TrimSpace(idText)); err == nil && n == id {
			return true
		}
	}
	return false
}
