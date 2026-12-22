package keyprovider

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// yes is how a header or a setting says so.
const yes = "true"

// defaultVaultJWTFile is where the Helm chart mounts the pod's token for Vault.
const defaultVaultJWTFile = "/var/run/secrets/vaultly-vault/token"

// vaultKeyName is a Transit mount's path and the key's name.
var vaultKeyName = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$`)

// vaultTransit uses HashiCorp Vault's Transit engine, or OpenBao's.
type vaultTransit struct {
	addr   string
	client *http.Client
	header http.Header
}

// newVault reads the variables Vault's own tools do: VAULT_ADDR, VAULT_TOKEN,
// VAULT_NAMESPACE, and VAULT_CACERT (a file) or VAULT_CACERT_BYTES. Instead of a token, VAULT_TOKEN_FILE names
// a file holding one (Vault Agent's), or VAULT_K8S_ROLE signs in with the pod's
// token.
func newVault(ctx context.Context, getenv func(string) string) (*vaultTransit, error) {
	addr, err := vaultAddr(getenv("VAULT_ADDR"), getenv("VAULT_ALLOW_INSECURE"))
	if err != nil {
		return nil, err
	}
	roots, err := vaultRoots(getenv("VAULT_CACERT_BYTES"), getenv("VAULT_CACERT"))
	if err != nil {
		return nil, err
	}
	v := &vaultTransit{addr: addr, client: newClient(roots), header: http.Header{"X-Vault-Request": {yes}}}
	if ns := getenv("VAULT_NAMESPACE"); ns != "" {
		v.header.Set("X-Vault-Namespace", ns)
	}
	token, err := v.signIn(ctx, getenv)
	if err != nil {
		return nil, err
	}
	v.header.Set("X-Vault-Token", token)
	return v, nil
}

// vaultAddr checks VAULT_ADDR. The data key crosses this connection in the
// clear, so without TLS it takes this machine or an explicit setting.
func vaultAddr(raw, allowInsecure string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" {
		return "", fmt.Errorf("%w: VAULT_ADDR must be Vault's URL, like https://vault.example.com:8200", ErrProvider)
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme == "http" && !local && allowInsecure != yes {
		return "", fmt.Errorf("%w: VAULT_ADDR must be https: the master key crosses this connection. On a network you trust, set VAULT_ALLOW_INSECURE=true", ErrProvider)
	}
	return strings.TrimRight(raw, "/"), nil
}

// vaultRoots are the authorities to trust instead of the system's, or nil.
func vaultRoots(pem, file string) (*x509.CertPool, error) {
	if pem == "" && file == "" {
		return nil, nil
	}
	if pem == "" {
		b, err := os.ReadFile(file) //nolint:gosec // the operator's setting
		if err != nil {
			return nil, fmt.Errorf("%w: VAULT_CACERT: %w", ErrProvider, err)
		}
		pem = string(b)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(pem)) {
		return nil, fmt.Errorf("%w: VAULT_CACERT or VAULT_CACERT_BYTES holds no certificate", ErrProvider)
	}
	return roots, nil
}

func (v *vaultTransit) signIn(ctx context.Context, getenv func(string) string) (string, error) {
	if token := strings.TrimSpace(getenv("VAULT_TOKEN")); token != "" {
		return token, nil
	}
	if file := getenv("VAULT_TOKEN_FILE"); file != "" {
		return readToken("VAULT_TOKEN_FILE", file)
	}
	role := getenv("VAULT_K8S_ROLE")
	if role == "" {
		return "", fmt.Errorf("%w: set VAULT_TOKEN, VAULT_TOKEN_FILE or VAULT_K8S_ROLE", ErrProvider)
	}
	file, mount := getenv("VAULT_K8S_TOKEN_FILE"), getenv("VAULT_K8S_MOUNT")
	if file == "" {
		file = defaultVaultJWTFile
	}
	if mount == "" {
		mount = "kubernetes"
	}
	jwt, err := readToken("VAULT_K8S_TOKEN_FILE", file)
	if err != nil {
		return "", err
	}
	var out struct {
		Auth struct {
			ClientToken string `json:"client_token"` //nolint:tagliatelle // Vault's name
		} `json:"auth"`
	}
	login := v.addr + "/v1/auth/" + strings.Trim(mount, "/") + "/login"
	if err := postJSON(ctx, v.client, login, v.header, map[string]string{"role": role, "jwt": jwt}, &out); err != nil {
		return "", fmt.Errorf("sign in to Vault as %q: %w", role, err)
	}
	if out.Auth.ClientToken == "" {
		return "", fmt.Errorf("%w: Vault's sign-in gave no token", ErrProvider)
	}
	return out.Auth.ClientToken, nil
}

func readToken(setting, file string) (string, error) {
	b, err := os.ReadFile(file) //nolint:gosec // the operator's setting
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", ErrProvider, setting, err)
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return "", fmt.Errorf("%w: %s: the file is empty", ErrProvider, setting)
	}
	return token, nil
}

// transitRequest is a Transit call's body; either Plaintext or Ciphertext.
type transitRequest struct {
	Plaintext  []byte `json:"plaintext,omitempty"`
	Ciphertext string `json:"ciphertext,omitempty"`
	AAD        []byte `json:"associated_data"` //nolint:tagliatelle // Vault's name
}

func (v *vaultTransit) Seal(ctx context.Context, name string, dataKey []byte, id crypto.KeyID) (sealed []byte, canonical string, err error) {
	var out struct {
		Data struct {
			Ciphertext string `json:"ciphertext"`
		} `json:"data"`
	}
	err = v.call(ctx, "encrypt", name, transitRequest{Plaintext: dataKey, AAD: []byte(binding(id))}, &out)
	if err != nil {
		return nil, "", err
	}
	return []byte(out.Data.Ciphertext), name, nil
}

func (v *vaultTransit) Open(ctx context.Context, name string, sealed []byte, id crypto.KeyID) ([]byte, error) {
	var out struct {
		Data struct {
			Plaintext []byte `json:"plaintext"`
		} `json:"data"`
	}
	err := v.call(ctx, "decrypt", name, transitRequest{Ciphertext: string(sealed), AAD: []byte(binding(id))}, &out)
	if err != nil {
		return nil, err
	}
	return out.Data.Plaintext, nil
}

func (v *vaultTransit) call(ctx context.Context, op, name string, in, out any) error {
	if !vaultKeyName.MatchString(name) || path.Clean(name) != name || strings.HasPrefix(name, "..") {
		return fmt.Errorf("%w: the Vault key must be MOUNT/KEY, like transit/vaultly", ErrEntry)
	}
	mount, key := path.Split(name)
	return postJSON(ctx, v.client, v.addr+"/v1/"+mount+op+"/"+key, v.header, in, out)
}
