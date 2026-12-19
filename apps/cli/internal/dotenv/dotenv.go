// Package dotenv turns a vault's secrets into environment variables, and
// writes them as a .env file (ADR-066).
//
// An env_file secret contributes the variables in its content, as written.
// Every other secret contributes one variable per value field, named
// LABEL_FIELD in upper snake case ("Prod DB" password → PROD_DB_PASSWORD;
// "Stripe" key → STRIPE_KEY); notes and the environment field are
// descriptions, not configuration, and are left out, as are secure notes
// whole. Custom fields give LABEL_NAME too, on any other type. Two secrets
// giving one name is an error rather than a silent choice.
package dotenv

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// Secret is what the mapping needs of a revealed secret.
type Secret struct {
	Label  string
	Type   string
	Fields map[string]string
	// Custom are the fields its people named, in order: each gives a
	// variable like a type's own field does, none skipped.
	Custom []Field
}

// Field is one named value.
type Field struct {
	Name  string
	Value string
}

// EnvFileType is the secret type whose content is a .env file.
const EnvFileType = "env_file"

// SecureNoteType is the secret type that's prose: it gives no variables.
const SecureNoteType = "secure_note"

// skippedFields are descriptions, not configuration.
var skippedFields = []string{"notes", "environment"}

// Vars maps secrets to variables; it fails on a name two secrets share or
// a variable name that can't be one. A custom field that can't give a
// variable (its name makes no valid one, or the same one as another field
// of its secret) is skipped instead, and named in skipped: one teammate's
// "Código" mustn't stop every job that reads the vault.
func Vars(secrets []Secret) (vars map[string]string, skipped []string, err error) {
	out := map[string]string{}
	from := map[string]string{}
	add := func(name, value, label string) error {
		if !validName(name) {
			return fmt.Errorf("secret %q gives %q, which isn't a valid variable name", label, name)
		}
		if prev, ok := from[name]; ok {
			return fmt.Errorf("secrets %q and %q both give %s; rename one", prev, label, name)
		}
		out[name], from[name] = value, label
		return nil
	}
	for i := range secrets {
		s := &secrets[i]
		if s.Type == SecureNoteType {
			continue
		}
		own, skip, err := secretVars(s)
		if err != nil {
			return nil, nil, err
		}
		skipped = append(skipped, skip...)
		for j := range own {
			if err := add(own[j].Name, own[j].Value, s.Label); err != nil {
				return nil, nil, err
			}
		}
	}
	return out, skipped, nil
}

// secretVars are one secret's variables, in a stable order: an env file's
// own, or LABEL_FIELD for each other field with a value, then LABEL_NAME
// for each custom field with one.
func secretVars(s *Secret) (out []Field, skipped []string, err error) {
	prefix := upperSnake(s.Label)
	if s.Type == EnvFileType {
		vars, err := Parse(s.Fields["content"])
		if err != nil {
			return nil, nil, fmt.Errorf("secret %q: %w", s.Label, err)
		}
		for _, name := range sortedKeys(vars) {
			out = append(out, Field{Name: name, Value: vars[name]})
		}
	} else {
		for _, field := range sortedKeys(s.Fields) {
			if !slices.Contains(skippedFields, field) && s.Fields[field] != "" {
				out = append(out, Field{Name: prefix + "_" + upperSnake(field), Value: s.Fields[field]})
			}
		}
	}
	for i := range s.Custom {
		c := &s.Custom[i]
		if c.Value == "" {
			continue
		}
		name := prefix + "_" + upperSnake(c.Name)
		taken := slices.ContainsFunc(out, func(f Field) bool { return f.Name == name })
		if upperSnake(c.Name) == "" || !validName(name) || taken {
			skipped = append(skipped, fmt.Sprintf("%q field %q", s.Label, c.Name))
			continue
		}
		out = append(out, Field{Name: name, Value: c.Value})
	}
	return out, skipped, nil
}

// upperSnake turns "Prod DB" into PROD_DB and "privateKey" into
// PRIVATE_KEY: words split on anything not a letter or digit, and before
// an upper-case letter that follows a lower-case one.
func upperSnake(s string) string {
	var b strings.Builder
	prevLower, pendingSep := false, false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if unicode.IsUpper(r) && prevLower {
				pendingSep = true
			}
			if pendingSep && b.Len() > 0 {
				b.WriteByte('_')
			}
			pendingSep = false
			b.WriteRune(unicode.ToUpper(r))
			prevLower = unicode.IsLower(r) || unicode.IsDigit(r)
		default:
			pendingSep, prevLower = true, false
		}
	}
	return b.String()
}

// validName is a portable variable name: a letter or underscore, then
// letters, digits and underscores, ASCII only.
func validName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		ok := r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// Parse reads .env content: NAME=value lines, with blank lines, # comments
// and an optional "export " prefix; values may be 'single-quoted'
// (literal), "double-quoted" (with \n, \r, \t and backslash escapes) or
// bare (trailing " # comment" removed, spaces trimmed). Quoted values may
// span lines, as a PEM key does, and keep their whitespace.
func Parse(content string) (map[string]string, error) {
	out := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		// Only the left: a quoted value's trailing spaces are its own.
		text := strings.TrimLeft(lines[i], " \t")
		if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "#") {
			continue
		}
		text = strings.TrimPrefix(text, "export ")
		name, value, ok := strings.Cut(text, "=")
		name = strings.TrimSpace(name)
		if !ok || !validName(name) {
			return nil, fmt.Errorf("line %d isn't NAME=value", i+1)
		}
		v, used, err := parseValue(strings.TrimLeft(value, " \t"), lines[i+1:])
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out[name] = v
		i += used
	}
	return out, nil
}

// parseValue reads one value; a double-quoted one may go on into the
// following lines, and used is how many of them it took.
func parseValue(value string, following []string) (v string, used int, err error) {
	switch {
	case strings.HasPrefix(value, "'"):
		var parts []string
		line := value[1:]
		for {
			if end := strings.IndexByte(line, '\''); end >= 0 {
				return strings.Join(append(parts, line[:end]), "\n"), used, nil
			}
			parts = append(parts, line)
			if used == len(following) {
				return "", 0, errors.New("unclosed '")
			}
			line = following[used]
			used++
		}
	case strings.HasPrefix(value, `"`):
		part, more := doubleQuoted(value[1:])
		parts := []string{part}
		for more {
			if used == len(following) {
				return "", 0, errors.New(`unclosed "`)
			}
			part, more = doubleQuoted(following[used])
			parts = append(parts, part)
			used++
		}
		return strings.Join(parts, "\n"), used, nil
	default:
		if i := strings.Index(value, " #"); i >= 0 {
			value = value[:i]
		}
		return strings.TrimSpace(value), 0, nil
	}
}

// doubleQuoted reads a double-quoted value up to its closing quote;
// more reports that the value goes on to the next line.
func doubleQuoted(s string) (value string, more bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(unescape(s[i]))
		case c == '"':
			return b.String(), false
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}

func unescape(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	default:
		return c
	}
}

// Format writes vars as .env lines, sorted by name. A value is bare when
// it's plain, 'single-quoted' when it has no single quote or carriage
// return, and "double-quoted" with escapes otherwise. Newlines are written
// as newlines. It reads back the same with Parse, and with a shell's
// source (which expands nothing in it), but for a carriage return.
func Format(vars map[string]string) string {
	var b strings.Builder
	for _, name := range sortedKeys(vars) {
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(quote(vars[name]))
		b.WriteByte('\n')
	}
	return b.String()
}

func quote(v string) string {
	switch {
	case v != "" && strings.IndexFunc(v, notPlain) < 0:
		return v
	case !strings.ContainsAny(v, "'\r"): // newlines included: single quotes may span lines
		return "'" + v + "'"
	default:
		// $ and ` too, so a shell sourcing the file reads it literally.
		// Newlines stay real: a shell reads "\n" as a backslash and an n.
		// A carriage return is escaped (Parse reads \r back; a shell
		// doesn't, but a bare CR would be lost to CRLF line endings).
		r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", `\r`, "$", `\$`, "`", "\\`")
		return `"` + r.Replace(v) + `"`
	}
}

// notPlain is a character that needs quoting.
func notPlain(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_-./:@+,", r)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// unsafeNames are variables that make a program load or run other code:
// the dynamic loader's, shells', and language runtimes' hooks. A vault's
// editors aren't necessarily the people running vaultly run, so a vault
// may not set them unless the person asks (ADR-066).
var unsafeNames = []string{
	"PATH", "IFS", "ENV", "BASH_ENV", "SHELLOPTS", "BASHOPTS", "PS4", "PROMPT_COMMAND", "CDPATH",
	"NODE_OPTIONS", "NODE_PATH", "PERL5OPT", "PERL5LIB", "PERLLIB", "RUBYOPT", "RUBYLIB",
	"PYTHONPATH", "PYTHONSTARTUP", "PYTHONHOME", "PYTHONINSPECT", "PYTHONWARNINGS",
	"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "JDK_JAVA_OPTIONS", "GCONV_PATH", "LOCPATH",
	"HOSTALIASES", "RES_OPTIONS", "EDITOR", "VISUAL", "PAGER", "SSH_ASKPASS", "SUDO_ASKPASS",
	// Where shells and tools read their startup files and config from.
	"HOME", "SHELL", "ZDOTDIR", "LESSOPEN", "LESSCLOSE", "LESSKEY", "INPUTRC", "BROWSER",
	"CLASSPATH", "PYTHONUSERBASE", "PERL5DB", "PHPRC", "PHP_INI_SCAN_DIR", "KUBECONFIG",
	"ELECTRON_RUN_AS_NODE", "DOCKER_HOST", "DOCKER_CONFIG",
	// Where traffic goes and whom it trusts: a proxy sees every request,
	// credentials included, and an added CA lets it read TLS too.
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "FTP_PROXY",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE",
	"NODE_TLS_REJECT_UNAUTHORIZED", "PYTHONHTTPSVERIFY", "NODE_USE_ENV_PROXY", "SSLKEYLOGFILE",
	"AWS_CA_BUNDLE", "GRPC_DEFAULT_SSL_ROOTS_FILE_PATH", "CURL_HOME", "WGETRC",
	// Compilers, linkers and their flags: a build runs what they name.
	"CC", "CXX", "FC", "AR", "LD", "CPP", "PKG_CONFIG", "PKG_CONFIG_PATH",
	"CFLAGS", "CXXFLAGS", "CPPFLAGS", "LDFLAGS", "MAKEFLAGS",
	// Go's fetch and toolchain settings, by name: a GO prefix would also
	// refuse GOOGLE_APPLICATION_CREDENTIALS and the like.
	"GOFLAGS", "GOPROXY", "GOSUMDB", "GONOSUMDB", "GONOPROXY", "GOINSECURE", "GOPRIVATE", "GOTOOLCHAIN", "GOENV",
	"GOAUTH", "GOROOT", "GOEXPERIMENT",
}

// unsafePrefixes cover families: the loaders (LD_, DYLD_), exported bash
// functions, config locations (XDG_), git's, Lua's, Ruby's and the package
// managers' hooks, and vaultly's own settings.
var unsafePrefixes = []string{
	"LD_", "DYLD_", "BASH_FUNC_", "GIT_", "VAULTLY_", "XDG_", "LUA_", "GEM_", "BUNDLE_",
	"NPM_CONFIG_", "YARN_", "PIP_", "CGO_",
}

// Unsafe returns the names in vars that could make a program run other
// code, sorted.
func Unsafe(vars map[string]string) []string {
	var out []string
	for _, name := range sortedKeys(vars) {
		upper := strings.ToUpper(name) // Windows names ignore case
		if slices.Contains(unsafeNames, upper) || slices.ContainsFunc(unsafePrefixes, func(p string) bool {
			return strings.HasPrefix(upper, p)
		}) {
			out = append(out, name)
		}
	}
	return out
}
