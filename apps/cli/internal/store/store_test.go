package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

// mapKeyring is an in-memory keychain; broken makes every call fail, as on
// a machine without one.
type mapKeyring struct {
	items  map[string]string
	broken bool
}

var errNoKeychain = errors.New("no keychain")

func (m *mapKeyring) Get(s, u string) (string, error) {
	if m.broken {
		return "", errNoKeychain
	}
	v, ok := m.items[s+"/"+u]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *mapKeyring) Set(s, u, v string) error {
	if m.broken {
		return errNoKeychain
	}
	m.items[s+"/"+u] = v
	return nil
}

func (m *mapKeyring) Delete(s, u string) error {
	if m.broken {
		return errNoKeychain
	}
	if _, ok := m.items[s+"/"+u]; !ok {
		return keyring.ErrNotFound
	}
	delete(m.items, s+"/"+u)
	return nil
}

func open(t *testing.T, k Keyring) (s *Store, dir string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "vaultly")
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if k != nil {
		s.WithKeyring(k)
	}
	return s, dir
}

func TestConfigRoundTrip(t *testing.T) {
	s, _ := open(t, nil)
	c, err := s.Config()
	if err != nil || c != (Config{}) {
		t.Fatalf("no config yet should be empty, got %+v, %v", c, err)
	}
	want := Config{Server: "https://vault.example.com", Workspace: "ws-1"}
	if err = s.SaveConfig(want); err != nil {
		t.Fatal(err)
	}
	if c, err = s.Config(); err != nil || c != want {
		t.Fatalf("Config = %+v, %v; want %+v", c, err, want)
	}
}

func TestSessionPrefersTheKeychain(t *testing.T) {
	k := &mapKeyring{items: map[string]string{}}
	s, dir := open(t, k)
	sess := &Session{Server: "https://v.example", Email: "a@example.com", RefreshToken: "r1"}
	where, err := s.SaveSession(sess)
	if err != nil {
		t.Fatal(err)
	}
	if where != Keychain {
		t.Fatalf("saved to %s, want the keychain", where)
	}
	if _, statErr := os.Stat(filepath.Join(dir, sessionFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("the session must not also be written to a file")
	}
	got, err := s.Session()
	if err != nil || got == nil || got.RefreshToken != sess.RefreshToken || got.Server != sess.Server {
		t.Fatalf("Session = %+v, %v", got, err)
	}
	if err = s.DeleteSession(); err != nil {
		t.Fatal(err)
	}
	if got, err = s.Session(); err != nil || got != nil {
		t.Fatalf("after delete, Session = %+v, %v", got, err)
	}
}

func TestSessionFallsBackToAPrivateFile(t *testing.T) {
	s, dir := open(t, &mapKeyring{broken: true})
	sess := &Session{Server: "https://v.example", Email: "a@example.com", RefreshToken: "r1"}
	where, err := s.SaveSession(sess)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, sessionFile)
	if where != path {
		t.Fatalf("saved to %s, want %s", where, path)
	}
	if runtime.GOOS != "windows" {
		requireMode(t, path, 0o600)
		requireMode(t, dir, 0o700)
	}
	got, err := s.Session()
	if err != nil || got == nil || got.RefreshToken != sess.RefreshToken || got.Server != sess.Server {
		t.Fatalf("Session = %+v, %v", got, err)
	}
	if err = s.DeleteSession(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("logout must remove the session file")
	}
}

func requireMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != want {
		t.Fatalf("%s has mode %o, want %o", path, perm, want)
	}
}

func TestSavingToTheKeychainRemovesAnOldFile(t *testing.T) {
	s, dir := open(t, nil)
	if _, err := s.SaveSession(&Session{RefreshToken: "old"}); err != nil {
		t.Fatal(err)
	}
	s.WithKeyring(&mapKeyring{items: map[string]string{}})
	if _, err := s.SaveSession(&Session{RefreshToken: "new"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("an older session file should be removed once the keychain holds the session")
	}
}

// flakyKeyring takes the first save and refuses the rest, as a keychain
// that locks between two runs.
type flakyKeyring struct {
	mapKeyring
	sets int
}

func (f *flakyKeyring) Set(s, u, v string) error {
	f.sets++
	if f.sets > 1 {
		return errNoKeychain
	}
	return f.mapKeyring.Set(s, u, v)
}

func (f *flakyKeyring) Delete(string, string) error { return errNoKeychain }

func TestTheNewerCopyWinsWhenTheKeychainRefusesASave(t *testing.T) {
	s, _ := open(t, &flakyKeyring{mapKeyring: mapKeyring{items: map[string]string{}}})
	if _, err := s.SaveSession(&Session{RefreshToken: "old"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	where, err := s.SaveSession(&Session{RefreshToken: "rotated"})
	if err != nil || where == Keychain {
		t.Fatalf("the second save should go to the file: %s, %v", where, err)
	}
	got, err := s.Session()
	if err != nil || got == nil || got.RefreshToken != "rotated" {
		t.Fatalf("Session = %+v, %v; the stale keychain copy must not win", got, err)
	}
}

func TestDeleteReportsASessionTheKeychainKept(t *testing.T) {
	k := &flakyKeyring{mapKeyring: mapKeyring{items: map[string]string{}}}
	s, _ := open(t, k)
	if _, err := s.SaveSession(&Session{RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(); !errors.Is(err, errStillInKeychain) {
		t.Fatalf("DeleteSession = %v, want errStillInKeychain", err)
	}
	noKeychain, _ := open(t, &mapKeyring{broken: true})
	if _, err := noKeychain.SaveSession(&Session{RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	if err := noKeychain.DeleteSession(); err != nil {
		t.Fatalf("no keychain at all, the session in the file: no error, got %v", err)
	}
	// A locked keychain refuses to read as well as to delete: with no file,
	// the session can only be in it still.
	locked, _ := open(t, &mapKeyring{broken: true})
	if err := locked.DeleteSession(); !errors.Is(err, errStillInKeychain) {
		t.Fatalf("a locked keychain: DeleteSession = %v, want errStillInKeychain", err)
	}
}

func TestNoHomeStillServesATokenUser(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", "")
	s, err := Open("", false)
	if err != nil {
		t.Fatalf("Open without a home: %v", err)
	}
	if c, err := s.Config(); err != nil || c != (Config{}) {
		t.Fatalf("Config = %+v, %v; want empty", c, err)
	}
	if got, err := s.Session(); err != nil || got != nil {
		t.Fatalf("Session = %+v, %v; want none", got, err)
	}
	if err := s.SaveConfig(Config{Server: "x"}); err == nil {
		t.Fatal("saving settings without a home should say why it can't")
	}
	if _, err := s.SaveSession(&Session{}); err == nil {
		t.Fatal("saving a session without a home should say why it can't")
	}
	if err := s.DeleteSession(); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
}

// A keychain without a home: the save goes there, and nothing in the
// working directory is touched.
func TestNoHomeKeychainSaveLeavesTheWorkingDirectoryAlone(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	s, err := Open("", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile(sessionFile, []byte("not ours"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.WithKeyring(&mapKeyring{items: map[string]string{}})
	if where, err := s.SaveSession(&Session{}); err != nil || where != Keychain {
		t.Fatalf("SaveSession = %q, %v; want the keychain", where, err)
	}
	if _, err := os.Stat(sessionFile); err != nil {
		t.Fatalf("a session.json in the working directory was touched: %v", err)
	}
}

func TestNoHomeNoKeychainLogsOutCleanly(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	s, err := Open("", false)
	if err != nil {
		t.Fatal(err)
	}
	s.WithKeyring(&mapKeyring{broken: true})
	if err := s.DeleteSession(); err != nil {
		t.Fatalf("DeleteSession with no home and no keychain: %v", err)
	}
}
