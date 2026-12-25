package service

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// CustomField is a field the user names, on a secret of any type (Slice
// 9.2): a recovery code on a login, a region on an API key. Hidden ones
// are masked until revealed, like a type's sensitive fields.
type CustomField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Hidden bool   `json:"hidden"`
}

// Custom field limits.
const (
	SecretMaxCustomFields = 20
	CustomFieldNameMaxLen = 64
)

// customFieldsKey holds a version's custom fields inside its encrypted
// blob, as JSON (ADR-069). The blob stays a JSON object of strings, so a
// version written before custom fields reads as having none, and a type's
// own field names never start with "$".
const customFieldsKey = "$custom"

// Standard is the type's own fields, without the custom ones.
func (f SecretFields) Standard() SecretFields {
	out := make(SecretFields, len(f))
	for k, v := range f {
		if k != customFieldsKey {
			out[k] = v
		}
	}
	return out
}

// Custom is the version's custom fields, in the order they were given;
// none for a version that has none. A malformed list is an error: it can
// only come from a blob this code didn't write.
func (f SecretFields) Custom() ([]CustomField, error) {
	raw, ok := f[customFieldsKey]
	if !ok || raw == "" {
		return nil, nil
	}
	var out []CustomField
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("%w: malformed custom fields", ErrSecretDecrypt)
	}
	return out, nil
}

// SplitSecretFields separates a decrypted blob into the type's fields and
// the custom ones, for the wire. A blob from openSecretFields always
// splits: it checked the custom fields.
func SplitSecretFields(f SecretFields) (SecretFields, []CustomField, error) {
	if f == nil {
		return nil, nil, nil
	}
	custom, err := f.Custom()
	if err != nil {
		return nil, nil, err
	}
	return f.Standard(), custom, nil
}

// withCustom returns the type's fields with the custom ones added under
// customFieldsKey (left out when there are none, so a secret without them
// seals as before).
func withCustom(standard SecretFields, custom []CustomField) (SecretFields, error) {
	out := standard.Standard()
	if len(custom) == 0 {
		return out, nil
	}
	raw, err := json.Marshal(custom)
	if err != nil {
		return nil, fmt.Errorf("encode custom fields: %w", err)
	}
	out[customFieldsKey] = string(raw)
	return out, nil
}

// normalizeCustomFields checks custom fields: a name on one line, unique
// (ignoring case) and not one of the type's own fields; a value within the
// field limit. Names are trimmed; values are kept as given.
func normalizeCustomFields(schema *secretSchema, in []CustomField) ([]CustomField, error) {
	if len(in) > SecretMaxCustomFields {
		return nil, invalidField("customFields", "can hold at most %d fields", SecretMaxCustomFields)
	}
	out := make([]CustomField, 0, len(in))
	seen := make([]string, 0, len(in))
	for i := range in {
		f := &in[i]
		at := fmt.Sprintf("customFields[%d]", i)
		name := strings.TrimSpace(f.Name)
		if name == "" || utf8.RuneCountInString(name) > CustomFieldNameMaxLen || hasControl(name) {
			return nil, invalidField(at+".name", "must be 1 to %d characters on one line", CustomFieldNameMaxLen)
		}
		folded := strings.ToLower(name)
		if slices.ContainsFunc(schema.fields, func(n string) bool { return strings.EqualFold(n, folded) }) {
			return nil, invalidField(at+".name", "%q is already a field of this secret type", name)
		}
		if slices.Contains(seen, folded) {
			return nil, invalidField(at+".name", "%q is used twice", name)
		}
		seen = append(seen, folded)
		if len(f.Value) > SecretFieldMaxBytes {
			return nil, invalidField(at+".value", "must be at most %d bytes", SecretFieldMaxBytes)
		}
		if !utf8.ValidString(f.Value) {
			return nil, invalidField(at+".value", "must be valid UTF-8")
		}
		out = append(out, CustomField{Name: name, Value: f.Value, Hidden: f.Hidden})
	}
	return out, nil
}

// lookupField is one field of a decrypted blob by name: the type's own
// first, then a custom field. Never the custom fields' raw list.
func lookupField(f SecretFields, name string) (value string, found bool, err error) {
	if name == customFieldsKey {
		return "", false, nil
	}
	if v, ok := f[name]; ok {
		return v, true, nil
	}
	custom, err := f.Custom()
	if err != nil {
		return "", false, err
	}
	if i := slices.IndexFunc(custom, func(c CustomField) bool { return c.Name == name }); i >= 0 {
		return custom[i].Value, true, nil
	}
	return "", false, nil
}

// SecretTypeFields is a type's own field names, in order (nil for an
// unknown type): an importer keeps custom fields clear of them.
func SecretTypeFields(t SecretType) []string {
	return slices.Clone(secretSchemas[t].fields)
}
