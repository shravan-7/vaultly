// Package store keeps the CLI's settings and a signed-in person's session.
//
// Settings (the server, the default workspace) are a JSON file in the
// user's config directory. The session (a refresh token, and the access
// token while it lasts) goes in the OS keychain; where there is none (a
// headless Linux box without a Secret Service), in a file beside the
// settings that only the user can read or write (0600, in a 0700
// directory).
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "vaultly-cli"
	configFile     = "config.json"
	sessionFile    = "session.json"
)

// Keychain is where SaveSession reports a session kept in the OS keychain.
const Keychain = "the system keychain"

// Config is the CLI's settings.
type Config struct {
	Server    string `json:"server,omitempty"`
	Workspace string `json:"workspace,omitempty"`
}

// Session is a signed-in person's tokens for one server.
type Session struct {
	Server       string `json:"server"`
	Email        string `json:"email"`
	RefreshToken string `json:"refreshToken"`
	AccessToken  string `json:"accessToken,omitempty"`
	// SavedAt orders copies: where both the keychain and the file hold
	// one (a keychain that took one save and refused the next), the newer
	// is the live one; the older holds a rotated, dead refresh token.
	SavedAt time.Time `json:"savedAt"`
}

// Keyring is the OS keychain; keyring.* in production, a map in tests.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type osKeyring struct{}

func (osKeyring) Get(s, u string) (string, error) { return keyring.Get(s, u) }
func (osKeyring) Set(s, u, v string) error        { return keyring.Set(s, u, v) }
func (osKeyring) Delete(s, u string) error        { return keyring.Delete(s, u) }

// Store reads and writes the settings and the session.
type Store struct {
	dir     string
	keyring Keyring
	// noDir is why there is no config directory, if there isn't.
	noDir error
}

// Open returns the store in dir, or the user's config directory
// (~/.config/vaultly, %AppData%\vaultly, ~/Library/Application
// Support/vaultly) when dir is empty. VAULTLY_NO_KEYRING keeps the
// session in the file even where a keychain exists.
func Open(dir string, useKeyring bool) (*Store, error) {
	s := &Store{dir: dir}
	if dir == "" {
		// No home (a system service without User=, a bare container): a
		// service token needs no files, so that still works; only keeping
		// settings or a sign-in fails, and says why.
		base, err := os.UserConfigDir()
		if err != nil {
			s.noDir = fmt.Errorf("%w (set HOME or XDG_CONFIG_HOME)", err)
		} else {
			s.dir = filepath.Join(base, "vaultly")
		}
	}
	if useKeyring {
		s.keyring = osKeyring{}
	}
	return s, nil
}

// WithKeyring swaps the keychain, for tests.
func (s *Store) WithKeyring(k Keyring) *Store {
	s.keyring = k
	return s
}

// homeless reports that there's no config directory, so no files.
func (s *Store) homeless() bool { return s.noDir != nil }

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

// Config reads the settings; none yet is an empty Config.
func (s *Store) Config() (Config, error) {
	if s.homeless() {
		return Config{}, nil
	}
	var c Config
	err := readJSON(s.path(configFile), &c)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	return c, err
}

// SaveConfig writes the settings.
func (s *Store) SaveConfig(c Config) error {
	if s.noDir != nil {
		return s.noDir
	}
	return writeJSON(s.dir, s.path(configFile), c)
}

// Session reads the session: the newer of the keychain's and the file's
// copies; none is (nil, nil).
func (s *Store) Session() (*Session, error) {
	fromKeyring := s.keyringSession()
	if s.homeless() {
		return fromKeyring, nil
	}
	var fromFile *Session
	var sess Session
	switch err := readJSON(s.path(sessionFile), &sess); {
	case err == nil:
		fromFile = &sess
	case errors.Is(err, fs.ErrNotExist):
	default:
		if fromKeyring == nil {
			return nil, err
		}
	}
	switch {
	case fromKeyring == nil:
		return fromFile, nil
	case fromFile == nil || !fromFile.SavedAt.After(fromKeyring.SavedAt):
		return fromKeyring, nil
	default:
		return fromFile, nil
	}
}

// keyringSession is the keychain's copy, if there is a keychain and it
// holds one.
func (s *Store) keyringSession() *Session {
	if s.keyring == nil {
		return nil
	}
	raw, err := s.keyring.Get(keyringService, "session")
	if err != nil {
		return nil
	}
	var sess Session
	if json.Unmarshal([]byte(raw), &sess) != nil {
		return nil
	}
	return &sess
}

// SaveSession stores the session: in the keychain if it takes it, else in
// the file. It reports where.
func (s *Store) SaveSession(sess *Session) (string, error) {
	sess.SavedAt = time.Now().UTC()
	raw, err := json.Marshal(sess) //nolint:gosec // storing the session's tokens is this function's job
	if err != nil {
		return "", err
	}
	if s.keyring != nil {
		if setErr := s.keyring.Set(keyringService, "session", string(raw)); setErr == nil {
			if s.homeless() {
				return Keychain, nil
			}
			// Don't leave an older copy in the file.
			if rmErr := os.Remove(s.path(sessionFile)); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				return "", rmErr
			}
			return Keychain, nil
		}
	}
	if s.noDir != nil {
		return "", s.noDir
	}
	if err := writeJSON(s.dir, s.path(sessionFile), sess); err != nil {
		return "", err
	}
	if s.keyring != nil {
		// The keychain refused this save; an older copy there must not be
		// used. Session prefers the newer copy anyway, so this is tidying.
		_ = s.keyring.Delete(keyringService, "session") //nolint:errcheck // best effort, see above
	}
	return s.path(sessionFile), nil
}

// errStillInKeychain: the keychain kept a session it was asked to delete.
var errStillInKeychain = errors.New("the session is still in the system keychain (is it locked?)")

// DeleteSession forgets the session wherever it is.
func (s *Store) DeleteSession() error {
	if s.keyring != nil {
		if err := s.keyring.Delete(keyringService, "session"); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			// No keychain at all is fine: then the session is in the file.
			// Without a file, the keychain is the only place it can be, and
			// one that refused (locked) still holds it. Without a home there's
			// no file, and a keychain that isn't there holds nothing.
			stillThere := s.keyringSession() != nil
			if !s.homeless() {
				_, statErr := os.Stat(s.path(sessionFile))
				stillThere = stillThere || errors.Is(statErr, fs.ErrNotExist)
			}
			if stillThere {
				return fmt.Errorf("%w: %w", errStillInKeychain, err)
			}
		}
	}
	if s.homeless() {
		return nil
	}
	if err := os.Remove(s.path(sessionFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// fillPrivate makes f readable only by the user, writes b and closes it.
func fillPrivate(f *os.File, b []byte) error {
	var err error
	if runtime.GOOS != "windows" {
		err = f.Chmod(0o600)
	}
	if err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		// On disk before the rename makes it the session: a crash must not
		// leave an empty file in place of a rotated token.
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path) //nolint:gosec // the user's own config file
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// writeJSON writes v to path atomically, readable only by the user.
func writeJSON(dir, path string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	// Gone after the rename; only a failed write leaves it to remove.
	defer os.Remove(tmp.Name()) //nolint:errcheck // best-effort cleanup of a temp file
	if err := fillPrivate(tmp, append(b, '\n')); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
