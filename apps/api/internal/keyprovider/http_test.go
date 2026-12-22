package keyprovider

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/shravan-7/vaultly/internal/crypto"
)

func TestMain(m *testing.M) {
	retryWait = time.Millisecond
	os.Exit(m.Run())
}

func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

// fakeGoogle answers as Cloud KMS does; the "ciphertext" is the request's
// plaintext and associated data. damage changes an answer.
func fakeGoogle(t *testing.T, damage func(map[string]any)) *googleKMS {
	t.Helper()
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		var in map[string][]byte
		var raw map[string]any
		body, _ := io.ReadAll(r.Body)
		assert.NoError(t, json.Unmarshal(body, &raw))
		assert.Contains(t, []string{"/v1/" + googleKey + ":encrypt", "/v1/" + googleKey + ":decrypt"}, r.URL.Path)
		in = map[string][]byte{}
		for _, k := range []string{"plaintext", "ciphertext", "additionalAuthenticatedData"} {
			v, ok := raw[k]
			if !ok {
				continue
			}
			b, _ := json.Marshal(v)
			var decoded []byte
			assert.NoError(t, json.Unmarshal(b, &decoded))
			in[k] = decoded
			assert.Equal(t, itoa(checksum(decoded)), raw[k+"Crc32c"], k)
		}
		var out map[string]any
		if strings.HasSuffix(r.URL.Path, ":encrypt") {
			sealed := append(append([]byte{}, in["additionalAuthenticatedData"]...), in["plaintext"]...)
			out = map[string]any{
				"ciphertext": sealed, "ciphertextCrc32c": itoa(checksum(sealed)),
				"verifiedPlaintextCrc32c": true, "verifiedAdditionalAuthenticatedDataCrc32c": true,
			}
		} else {
			key, ok := strings.CutPrefix(string(in["ciphertext"]), string(in["additionalAuthenticatedData"]))
			if !ok {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":{"code":400,"message":"Decryption failed"}}`)
				return
			}
			out = map[string]any{"plaintext": []byte(key), "plaintextCrc32c": itoa(checksum([]byte(key)))}
		}
		if damage != nil {
			damage(out)
		}
		assert.NoError(t, json.NewEncoder(w).Encode(out))
	})
	return &googleKMS{url: srv.URL, client: newClient(nil), tokens: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token"})}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

const googleKey = "projects/acme/locations/europe-west1/keyRings/vaultly/cryptoKeys/master"

// The checksum must be CRC32C, whatever the fake computes with it.
func TestGoogle_ChecksumIsCRC32C(t *testing.T) {
	assert.Equal(t, int64(0x8A9136AA), checksum(make([]byte, 32)))
}

// The metadata server is asked without a context: the deadline must hold.
func TestGoogle_AMetadataServerThatHangs(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	t.Setenv("GCE_METADATA_HOST", l.Addr().String())
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	t.Setenv("HOME", t.TempDir()) // no gcloud login
	t.Setenv("CLOUDSDK_CONFIG", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = OpenAll(ctx, FromEnv(), "2:gcpkms:"+googleKey+":c2VhbGVk")
	require.ErrorIs(t, err, ErrProvider)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(started), 5*time.Second)
}

func TestGoogle_RoundTrip(t *testing.T) {
	g := fakeGoogle(t, nil)
	entry, err := NewSealedKey(t.Context(), only(g), 2, GoogleKMS, googleKey)
	require.NoError(t, err)
	_, err = OpenAll(t.Context(), only(g), entry)
	require.NoError(t, err)
	_, err = OpenAll(t.Context(), only(g), "3"+strings.TrimPrefix(entry, "2"))
	require.ErrorIs(t, err, ErrProvider)
	require.ErrorContains(t, err, "Decryption failed")
}

func TestGoogle_RefusesADamagedAnswer(t *testing.T) {
	for name, damage := range map[string]func(map[string]any){
		"ciphertext":          func(m map[string]any) { m["ciphertextCrc32c"] = "1" },
		"unverified key":      func(m map[string]any) { m["verifiedPlaintextCrc32c"] = false },
		"unverified data":     func(m map[string]any) { delete(m, "verifiedAdditionalAuthenticatedDataCrc32c") },
		"plaintext":           func(m map[string]any) { m["plaintextCrc32c"] = "1" },
		"no plaintext at all": func(m map[string]any) { delete(m, "plaintext") },
	} {
		g := fakeGoogle(t, damage)
		_, err := NewSealedKey(t.Context(), only(g), 2, GoogleKMS, googleKey)
		require.ErrorIsf(t, err, ErrProvider, "%s", name)
	}
}

func TestProviders_RefuseABadKeyName(t *testing.T) {
	a, err := newAWS(t.Context(), env(nil))
	require.NoError(t, err)
	v := &vaultTransit{addr: "http://127.0.0.1:1", client: newClient(nil), header: http.Header{}}
	for name, c := range map[string]struct {
		p    Provider
		keys []string
	}{
		"google": {fakeGoogle(t, nil), []string{"", "master", googleKey + "/cryptoKeyVersions/1", googleKey + "/../x", googleKey + "?a=b"}},
		"aws":    {a, []string{"", "alias/vaultly", "arn:aws:s3:::bucket", "arn:aws:kms::111122223333:key/x"}},
		"vault":  {v, []string{"", "vaultly", "/transit/k", "transit/", "transit/../sys/seal", "../sys/k", "transit/k?x", "./transit/k"}},
	} {
		for _, key := range c.keys {
			_, _, err := c.p.Seal(t.Context(), key, make([]byte, crypto.KeySize), 2)
			require.ErrorIsf(t, err, ErrEntry, "%s %q", name, key)
			_, err = c.p.Open(t.Context(), key, []byte("x"), 2)
			require.ErrorIsf(t, err, ErrEntry, "%s %q", name, key)
		}
	}
}

func TestAWS_KeysOfItsOwnComeInPairs(t *testing.T) {
	_, err := newAWS(t.Context(), env(map[string]string{"AWS_KMS_ACCESS_KEY_ID": "a"}))
	require.ErrorIs(t, err, ErrProvider)
	a, err := newAWS(t.Context(), env(map[string]string{"AWS_KMS_ACCESS_KEY_ID": "a", "AWS_KMS_SECRET_ACCESS_KEY": "b"}))
	require.NoError(t, err)
	creds, err := a.cfg.Credentials.Retrieve(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "a", creds.AccessKeyID)
}

func TestVaultAddr(t *testing.T) {
	for _, ok := range []string{"https://vault.example.com:8200", "http://127.0.0.1:8200/", "http://localhost:8200", "http://[::1]:8200"} {
		_, err := vaultAddr(ok, "false")
		require.NoError(t, err, ok)
	}
	for _, bad := range []string{"", "vault:8200", "ftp://vault", "http://vault:8200", "http://10.0.0.1", "https://u:p@vault", "https://vault?x=y"} {
		_, err := vaultAddr(bad, "")
		require.ErrorIs(t, err, ErrProvider, bad)
	}
	_, err := vaultAddr("http://vault:8200", "true")
	require.NoError(t, err)
}

func TestVault_SignIn(t *testing.T) {
	dir := t.TempDir()
	file := func(name, content string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/auth/k8s/prod/login", r.URL.Path)
		assert.Equal(t, "team", r.Header.Get("X-Vault-Namespace"))
		var in map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&in))
		assert.Equal(t, map[string]string{"role": "vaultly", "jwt": "pod-jwt"}, in)
		_, _ = io.WriteString(w, `{"auth":{"client_token":"from-login"}}`)
	})
	for want, vars := range map[string]map[string]string{
		"given":     {"VAULT_TOKEN": "given", "VAULT_K8S_ROLE": "ignored"},
		"from-file": {"VAULT_TOKEN_FILE": file("token", "from-file\n")},
		"from-login": {
			"VAULT_K8S_ROLE": "vaultly", "VAULT_K8S_TOKEN_FILE": file("jwt", "pod-jwt"),
			"VAULT_K8S_MOUNT": "k8s/prod", "VAULT_NAMESPACE": "team",
		},
	} {
		vars["VAULT_ADDR"] = srv.URL
		v, err := newVault(t.Context(), env(vars))
		require.NoError(t, err)
		assert.Equal(t, want, v.header.Get("X-Vault-Token"))
	}
	for name, vars := range map[string]map[string]string{
		"nothing":      {},
		"empty file":   {"VAULT_TOKEN_FILE": file("empty", "\n")},
		"no such file": {"VAULT_TOKEN_FILE": filepath.Join(dir, "none")},
		"no pod token": {"VAULT_K8S_ROLE": "vaultly", "VAULT_K8S_TOKEN_FILE": filepath.Join(dir, "none")},
		"bad CA":       {"VAULT_TOKEN": "t", "VAULT_CACERT": file("ca", "not a certificate")},
	} {
		vars["VAULT_ADDR"] = srv.URL
		_, err := newVault(t.Context(), env(vars))
		require.ErrorIsf(t, err, ErrProvider, "%s", name)
	}
}

// A private authority: trusted when given, refused otherwise.
func TestVault_PrivateCA(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"ciphertext":"vault:v1:x"}}`)
	}))
	t.Cleanup(srv.Close)
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	file := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(file, []byte(ca), 0o600))
	for name, c := range map[string]struct {
		vars map[string]string
		ok   bool
	}{
		"bytes": {map[string]string{"VAULT_CACERT_BYTES": ca}, true},
		"file":  {map[string]string{"VAULT_CACERT": file}, true},
		"none":  {map[string]string{}, false},
	} {
		c.vars["VAULT_ADDR"], c.vars["VAULT_TOKEN"] = srv.URL, "t"
		v, err := newVault(t.Context(), env(c.vars))
		require.NoError(t, err)
		_, _, err = v.Seal(t.Context(), "transit/k", make([]byte, crypto.KeySize), 2)
		assert.Equalf(t, c.ok, err == nil, "%s: %v", name, err)
	}
}

func TestPostJSON(t *testing.T) {
	calls := 0
	answers := []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusOK}
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(answers[min(calls, len(answers)-1)])
		calls++
		_, _ = io.WriteString(w, `{"ok":true,"errors":["sealed"]}`)
	})
	var out struct{ OK bool }
	require.NoError(t, postJSON(t.Context(), newClient(nil), srv.URL, http.Header{}, nil, &out))
	assert.True(t, out.OK)
	assert.Equal(t, 3, calls, "a busy server is tried again")

	calls, answers = 0, []int{http.StatusForbidden}
	err := postJSON(t.Context(), newClient(nil), srv.URL, http.Header{}, nil, &out)
	require.ErrorIs(t, err, ErrProvider)
	require.ErrorContains(t, err, "sealed")
	assert.Equal(t, 1, calls, "a refusal isn't")

	calls, answers = 0, []int{http.StatusBadGateway}
	require.Error(t, postJSON(t.Context(), newClient(nil), srv.URL, http.Header{}, nil, &out))
	assert.Equal(t, attempts, calls)
}

// A redirect would hand the token and the key to another server.
func TestPostJSON_FollowsNoRedirect(t *testing.T) {
	other := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("followed") })
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	err := postJSON(t.Context(), newClient(nil), srv.URL, http.Header{"X-Vault-Token": {"t"}}, map[string]string{}, &struct{}{})
	require.ErrorContains(t, err, "307")
}

// The answer holds a key, so a decoding error doesn't quote it.
func TestPostJSON_DoesntQuoteTheAnswer(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"plaintext":"!secret!"}`) })
	var out googleOpenResponse
	err := postJSON(t.Context(), newClient(nil), srv.URL, http.Header{}, nil, &out)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}
