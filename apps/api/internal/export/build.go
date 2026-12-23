package export

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Secret is one secret as exported: its metadata and current values.
type Secret struct {
	Label          string            `json:"label"`
	Type           string            `json:"type"`
	Description    string            `json:"description,omitempty"`
	Tags           []string          `json:"tags"`
	EnvironmentTag string            `json:"environmentTag"`
	Status         string            `json:"status"`
	ExpiresAt      *time.Time        `json:"expiresAt,omitempty"`
	Version        int               `json:"version"`
	Fields         map[string]string `json:"fields"`
	// CustomFields are the fields the user named (Slice 9.2), in order;
	// left out when there are none.
	CustomFields []CustomField `json:"customFields,omitempty"`
}

// CustomField is a field the user named; Hidden ones are masked in the app.
type CustomField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Hidden bool   `json:"hidden"`
}

// Document is the JSON inside the ZIP.
type Document struct {
	Format     string    `json:"format"` // "vaultly-export/v1"
	Vault      string    `json:"vault"`
	Workspace  string    `json:"workspace"`
	ExportedAt time.Time `json:"exportedAt"`
	Secrets    []Secret  `json:"secrets"`
}

// envFileName is the .env file's name, and its extension.
const envFileName = ".env"

// Secret types the .env export carries (ADR-060).
const (
	typeAPIKey  = "api_key"
	typeEnvFile = "env_file"
)

// BuildEnv renders the vault's API keys and environment files as one .env
// file. API keys become NAME=value, the name derived from the label (upper
// snake case, made unique); environment files are included as they are,
// each under a comment naming it. Other types are left out, and counted in
// the header.
func BuildEnv(vault string, secrets []Secret, now time.Time) []byte {
	var b bytes.Buffer
	skipped := 0
	for i := range secrets {
		if t := secrets[i].Type; t != typeAPIKey && t != typeEnvFile {
			skipped++
		}
	}
	fmt.Fprintf(&b, "# Vaultly export of %s, %s\n", oneLine(vault), now.UTC().Format("2 Jan 2006 15:04 UTC"))
	fmt.Fprintf(&b, "# API keys and environment files only")
	if skipped > 0 {
		fmt.Fprintf(&b, "; %d other secret(s) left out (use the encrypted ZIP for everything)", skipped)
	}
	b.WriteString("\n")

	used := map[string]int{}
	for i := range secrets {
		s := &secrets[i]
		switch s.Type {
		case typeAPIKey:
			name := uniqueName(envName(s.Label), used)
			fmt.Fprintf(&b, "\n# %s\n%s=%s\n", oneLine(s.Label), name, envQuote(s.Fields["key"]))
		case typeEnvFile:
			content := strings.TrimRight(strings.ReplaceAll(s.Fields["content"], "\r\n", "\n"), "\n")
			fmt.Fprintf(&b, "\n# --- %s ---\n%s\n", oneLine(s.Label), content)
		}
	}
	return b.Bytes()
}

// envName turns a label into an environment variable name: "Stripe live
// key" becomes STRIPE_LIVE_KEY. A name can't start with a digit.
func envName(label string) string {
	var b strings.Builder
	underscore := false
	for _, r := range strings.ToUpper(label) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			underscore = false
		} else if !underscore && b.Len() > 0 {
			b.WriteByte('_')
			underscore = true
		}
	}
	name := strings.TrimRight(b.String(), "_")
	if name == "" {
		name = "SECRET"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name
}

// uniqueName is name, or name with the first number that makes it one no
// secret has yet: "A", "A 2" and "A" give A, A_2 and A_3.
// used holds, for each name taken, the last number tried after it.
func uniqueName(name string, used map[string]int) string {
	if used[name] == 0 {
		used[name] = 1
		return name
	}
	for {
		used[name]++
		unique := name + "_" + strconv.Itoa(used[name])
		if used[unique] == 0 {
			used[unique] = 1
			return unique
		}
	}
}

// envQuote quotes a value unless it's made only of characters that mean
// nothing to a shell or a dotenv parser, in the double-quoted form they
// read: backslash, double quote, dollar, backtick and newlines escaped. So
// `source .env` can't run anything in a value.
func envQuote(v string) string {
	if v != "" && strings.Trim(v, envSafe) == "" {
		return v
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "\n", `\n`, "\r", `\r`, "`", "\\`")
	return `"` + r.Replace(v) + `"`
}

// envSafe are the characters an unquoted value may hold.
const envSafe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_./:@%+,-"

// oneLine keeps a name on its comment line.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// BuildZipEntries is the ZIP's contents: every secret as JSON, the .env
// subset, and a README.
func BuildZipEntries(doc *Document) ([]ZipEntry, error) {
	js, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode export: %w", err)
	}
	readme := fmt.Sprintf(`Vaultly export of %q (workspace %q), %s.

secrets.json  every secret in the vault (not the trash), with its current
              values, as JSON (format %s).
.env          the API keys and environment files, as a .env file.

These are the values in plain text once unzipped. Keep the files somewhere
safe and delete them when you're done.
`, oneLine(doc.Vault), oneLine(doc.Workspace), doc.ExportedAt.UTC().Format("2 Jan 2006 15:04 UTC"), doc.Format)
	return []ZipEntry{
		{Name: "README.txt", Data: []byte(readme)},
		{Name: "secrets.json", Data: js},
		{Name: envFileName, Data: BuildEnv(doc.Vault, doc.Secrets, doc.ExportedAt)},
	}, nil
}

// passwordAlphabet leaves out characters that read alike (0/O, 1/l/I).
const passwordAlphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewPassword returns a random ZIP password: six groups of five characters
// (about 170 bits), easy to read out of an email and type.
func NewPassword() (string, error) {
	groups := make([]string, 6)
	alphabet := big.NewInt(int64(len(passwordAlphabet)))
	for g := range groups {
		var b [5]byte
		for i := range b {
			n, err := rand.Int(rand.Reader, alphabet)
			if err != nil {
				return "", fmt.Errorf("password: %w", err)
			}
			b[i] = passwordAlphabet[n.Int64()]
		}
		groups[g] = string(b[:])
	}
	return strings.Join(groups, "-"), nil
}

// FileName is what the download is called: vaultly-<vault>-<date>.<ext>.
func FileName(vault, format string, now time.Time) string {
	slug := strings.ToLower(strings.Trim(envName(vault), "_"))
	slug = strings.ReplaceAll(slug, "_", "-")
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	ext := ".zip"
	if format == "env" {
		ext = envFileName
	}
	return "vaultly-" + slug + "-" + now.UTC().Format("2006-01-02") + ext
}
