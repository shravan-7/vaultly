// Package keyprovider keeps master keys outside the server (Slice 12.1,
// ADR-081): AWS KMS, Google Cloud KMS or HashiCorp Vault's Transit engine
// seals a data key, and only the sealed form is in the settings. The process
// asks the provider to open it once, at startup, and holds it in memory like a
// key from the environment.
//
// A sealed key is an entry of VAULT_MASTER_KEYS:
//
//	id:provider:name:sealed
//
// name is the provider's own name for its key, and may contain ':' (an ARN
// does); sealed is base64, which doesn't. The key id is authenticated with the
// data key, so an entry can't be passed off under another id.
package keyprovider

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// The providers, as entries name them.
const (
	AWSKMS       = "awskms"
	GoogleKMS    = "gcpkms"
	VaultTransit = "vault"
)

var (
	// ErrEntry means an entry is malformed. Messages never echo the entry: a
	// mistyped one may hold a plain key.
	ErrEntry = errors.New("invalid sealed master key")
	// ErrProvider means the provider couldn't be asked, or refused.
	ErrProvider = errors.New("key provider")
)

// Provider seals and opens data keys with a key that never leaves it.
type Provider interface {
	// Seal encrypts dataKey with the named key. canonical is the name to keep:
	// a provider may resolve an alias, which could later point elsewhere.
	Seal(ctx context.Context, name string, dataKey []byte, id crypto.KeyID) (sealed []byte, canonical string, err error)
	// Open reverses Seal.
	Open(ctx context.Context, name string, sealed []byte, id crypto.KeyID) ([]byte, error)
}

// Providers finds a provider by name.
type Providers func(ctx context.Context, provider string) (Provider, error)

// binding is what a data key is authenticated with.
func binding(id crypto.KeyID) string { return "vaultly/master-key:" + strconv.Itoa(int(id)) }

// NewSealedKey makes a random data key and returns its VAULT_MASTER_KEYS entry.
// The key itself is never returned. It's opened once more first: an entry that
// can't be opened must be found out before anything is sealed with it.
func NewSealedKey(ctx context.Context, providers Providers, id crypto.KeyID, provider, name string) (string, error) {
	p, err := providers(ctx, provider)
	if err != nil {
		return "", err
	}
	key := make([]byte, crypto.KeySize)
	if _, err = rand.Read(key); err != nil {
		return "", fmt.Errorf("data key: %w", err)
	}
	sealed, canonical, err := p.Seal(ctx, name, key, id)
	if err != nil {
		return "", fmt.Errorf("seal with %s: %w", provider, err)
	}
	opened, err := p.Open(ctx, canonical, sealed, id)
	if err != nil {
		return "", fmt.Errorf("sealed, but opening it again with %s failed: %w", provider, err)
	}
	if subtle.ConstantTimeCompare(opened, key) != 1 {
		return "", fmt.Errorf("%w: %s opened another key than it sealed", ErrProvider, provider)
	}
	return strings.Join([]string{strconv.Itoa(int(id)), provider, canonical, base64.StdEncoding.EncodeToString(sealed)}, ":"), nil
}

// OpenAll returns VAULT_MASTER_KEYS with every sealed entry replaced by
// "id:hex". Plain entries are left as they are, for crypto.ParseKeyRing to
// check. With no sealed entry it asks no provider.
func OpenAll(ctx context.Context, providers Providers, multi string) (string, error) {
	entries := strings.Split(multi, ",")
	for i, text := range entries {
		e, ok, err := parseEntry(text)
		if err != nil {
			return "", err
		}
		if !ok {
			continue
		}
		p, err := providers(ctx, e.provider)
		if err != nil {
			return "", fmt.Errorf("master key %d: %w", e.id, err)
		}
		key, err := p.Open(ctx, e.name, e.sealed, e.id)
		if err != nil {
			return "", fmt.Errorf("master key %d: open with %s: %w", e.id, e.provider, err)
		}
		if len(key) != crypto.KeySize {
			return "", fmt.Errorf("%w: master key %d isn't %d bytes", ErrEntry, e.id, crypto.KeySize)
		}
		entries[i] = strconv.Itoa(int(e.id)) + ":" + hex.EncodeToString(key)
	}
	return strings.Join(entries, ","), nil
}

type entry struct {
	id             crypto.KeyID
	provider, name string
	sealed         []byte
}

// parseEntry reads one entry; ok is false for a plain one (id:hex).
func parseEntry(text string) (e entry, ok bool, err error) {
	idText, rest, _ := strings.Cut(strings.TrimSpace(text), ":")
	provider, rest, sealed := strings.Cut(rest, ":")
	if !sealed {
		return entry{}, false, nil
	}
	id, err := strconv.ParseUint(strings.TrimSpace(idText), 10, 16)
	if err != nil {
		return entry{}, false, fmt.Errorf("%w: VAULT_MASTER_KEYS entries start with a number", ErrEntry)
	}
	provider = strings.TrimSpace(provider)
	if !slices.Contains([]string{AWSKMS, GoogleKMS, VaultTransit}, provider) {
		return entry{}, false, fmt.Errorf("%w: key %d: the provider must be %s, %s or %s", ErrEntry, id, AWSKMS, GoogleKMS, VaultTransit)
	}
	at := strings.LastIndexByte(rest, ':')
	if at < 1 {
		return entry{}, false, fmt.Errorf("%w: key %d: want id:provider:name:sealed", ErrEntry, id)
	}
	blob, err := base64.StdEncoding.DecodeString(rest[at+1:])
	if err != nil || len(blob) == 0 {
		return entry{}, false, fmt.Errorf("%w: key %d: the sealed key isn't base64; copy the whole entry", ErrEntry, id)
	}
	return entry{id: crypto.KeyID(id), provider: provider, name: rest[:at], sealed: blob}, true, nil
}
