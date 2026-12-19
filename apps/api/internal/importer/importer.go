// Package importer reads other tools' exports into secrets (Slice 9.1,
// ADR-070): a .env file, a Bitwarden JSON export (unencrypted), a
// 1Password CSV, or any CSV with a column mapping.
//
// It works on the file's text in memory and returns rows for the secret
// service to check and create; it never writes anything. A row it can't
// map at all (a Bitwarden card, a .env line that isn't NAME=value) comes
// back as a problem with its reason; whether a mapped row is a valid
// secret is the service's call, made exactly as for one created by hand.
package importer

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/shravan-7/vaultly/internal/service"
)

// Format is a kind of file.
type Format string

// The formats.
const (
	FormatEnv         Format = "env"
	FormatBitwarden   Format = "bitwarden"
	FormatOnePassword Format = "1password"
	FormatCSV         Format = "csv"
)

// Formats lists them, for validation messages.
var Formats = []Format{FormatEnv, FormatBitwarden, FormatOnePassword, FormatCSV}

// EnvMode is how a .env file is imported.
type EnvMode string

const (
	// EnvAsFile keeps the file whole, as one environment-file secret.
	EnvAsFile EnvMode = "file"
	// EnvAsVariables makes one API-key secret per variable.
	EnvAsVariables EnvMode = "variables"
)

// Options tune a format; each format reads only its own.
type Options struct {
	// EnvMode for FormatEnv; EnvAsFile when empty.
	EnvMode EnvMode
	// Label is the environment-file secret's label (FormatEnv, EnvAsFile).
	Label string
	// Mapping is required by FormatCSV to import; without one, Parse
	// returns only the headers, so a client can build it.
	Mapping *Mapping
}

// Mapping says which CSV column feeds what.
type Mapping struct {
	Type service.SecretType
	// Label is the column holding the label: required.
	Label string
	// Fields maps the type's field names to columns.
	Fields      map[string]string
	Description string
	Tags        string
	// Rest makes every column not otherwise mapped a custom field.
	Rest bool
}

// Result is what a file holds.
type Result struct {
	Rows     []service.ImportRow
	Problems []service.ImportProblem
	// Headers are a CSV's columns, in order (CSV formats only).
	Headers []string
}

// Error is a whole file the importer can't read; it names why.
type Error struct{ Reason string }

func (e *Error) Error() string { return e.Reason }

func fail(format string, args ...any) error { return &Error{Reason: fmt.Sprintf(format, args...)} }

// fieldContent is the content field of env files and secure notes.
const fieldContent = "content"

// MaxColumns is the most columns a CSV may have.
const MaxColumns = 200

// tooMany is the error for a file with more secrets than an import takes,
// raised while reading so a huge file stops early.
func tooMany() error {
	return fail("the file holds more than %d secrets; split it", service.MaxImportRows)
}

// MaxContentBytes is the largest file Parse takes.
const MaxContentBytes = 4 << 20

// Parse reads content as format.
func Parse(format Format, content string, opts *Options) (Result, error) {
	if opts == nil {
		opts = &Options{}
	}
	if len(content) > MaxContentBytes {
		return Result{}, fail("the file is over %d MiB", MaxContentBytes>>20)
	}
	if !utf8.ValidString(content) {
		return Result{}, fail("the file isn't UTF-8 text")
	}
	content = strings.TrimPrefix(content, "\ufeff")
	if strings.TrimSpace(content) == "" {
		return Result{}, fail("the file is empty")
	}
	switch format {
	case FormatEnv:
		return parseEnv(content, opts)
	case FormatBitwarden:
		return parseBitwarden(content)
	case FormatOnePassword:
		return parseOnePassword(content)
	case FormatCSV:
		return parseMappedCSV(content, opts.Mapping)
	}
	return Result{}, fail("unknown format %q", format)
}

// IsError reports whether err is a file the importer can't read.
func IsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// customFields collects a row's custom fields, renaming any that would
// clash: with one of the type's own fields, or another custom field
// (ignoring case, as the service does). A clash gets " 2", " 3"… rather
// than failing the row over a name.
//
// It stops collecting one past the service's limit: that row is refused
// anyway ("can hold at most 20"), and a file with thousands of columns
// costs no more than one with 21.
type customFields struct {
	taken map[string]bool // lowercased
	list  []service.CustomField
}

func newCustomFields(t service.SecretType) *customFields {
	c := &customFields{taken: map[string]bool{}}
	for _, f := range service.SecretTypeFields(t) {
		c.taken[strings.ToLower(f)] = true
	}
	return c
}

func (c *customFields) add(name, value string, hidden bool) {
	if value == "" || len(c.list) > service.SecretMaxCustomFields {
		return
	}
	// Room for a suffix: with at most 21 fields and a type's handful, it's
	// never past " 99".
	name = oneLine(name, service.CustomFieldNameMaxLen-4)
	if name == "" {
		name = "Field"
	}
	unique := name
	for n := 2; c.taken[strings.ToLower(unique)]; n++ {
		unique = fmt.Sprintf("%s %d", name, n)
	}
	c.taken[strings.ToLower(unique)] = true
	c.list = append(c.list, service.CustomField{Name: unique, Value: value, Hidden: hidden})
}

// oneLine is s trimmed, on one line, cut to at most n runes.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = strings.TrimSpace(string([]rune(s)[:n]))
	}
	return s
}

// tag is s as a tag ("Work / Servers" → work-servers), or "" if nothing
// is left.
func tag(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-._")
	if len(out) > 32 {
		out = strings.Trim(out[:32], "-._")
	}
	return out
}

// tags turns a list like "work, servers; db" into tags.
func tags(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		if t := tag(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}
