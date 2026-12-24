package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
)

// secretValues are the values someone would have to stop knowing: the type's
// secret fields and the hidden custom ones. An env file and a note hold many
// values in one field, so each line of theirs counts by itself.
func secretValues(t SecretType, fields SecretFields) []string {
	return slices.Concat(secretValueReadings(t, fields)...)
}

// secretValueReadings are the same values, each with every way to read it: an
// env file's line has more than one.
func secretValueReadings(t SecretType, fields SecretFields) [][]string {
	var out [][]string
	for _, name := range secretSchemas[t].secret {
		out = append(out, fieldValueReadings(t, name, fields[name])...)
	}
	custom, _ := fields.Custom() //nolint:errcheck // checked as the blob was opened or built
	for i := range custom {
		if v := strings.TrimSpace(custom[i].Value); custom[i].Hidden && v != "" {
			out = append(out, []string{v})
		}
	}
	return out
}

// pemMarker is the first or last line of a PEM block, and nothing else.
var pemMarker = regexp.MustCompile(`^-{5}(BEGIN|END) [A-Z0-9 ]+-{5}$`)

// isPEMMarker reports whether that's all there is, quotes aside. It's the
// same in every key, so it says nothing about which key it is.
func isPEMMarker(s string) bool { return pemMarker.MatchString(strings.Trim(s, `"'`)) }

// envAssignment is the name before a line's value in an env file.
var envAssignment = regexp.MustCompile(`^(export\s+)?[A-Za-z_][A-Za-z0-9_.-]*\s*=\s*`)

// fieldValues are the separate values in one field, without the whitespace
// that doesn't change them.
func fieldValues(t SecretType, name, value string) []string {
	return slices.Concat(fieldValueReadings(t, name, value)...)
}

func fieldValueReadings(t SecretType, name, value string) [][]string {
	switch name {
	case fieldPrivateKey:
		// The same key with other line endings or indentation is the same key.
		value = strings.Join(strings.Fields(value), "")
	case fieldContent:
		return contentValues(t, value)
	default:
		value = strings.TrimSpace(value)
	}
	if value == "" {
		return nil
	}
	return [][]string{{value}}
}

// contentValues are the values in an env file's variables, or a note's lines.
func contentValues(t SecretType, content string) [][]string {
	var out [][]string
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		if isPEMMarker(line) {
			continue
		}
		if t == SecretTypeEnvFile {
			if readings := envLineValues(line); len(readings) > 0 {
				out = append(out, readings)
			}
		} else if line != "" {
			out = append(out, []string{line})
		}
	}
	return out
}

// envLineValues are the ways to read the value on an env file's line. Env
// files have no one syntax: a # may start a comment or be in the value, and a
// quote may end it or not. All readings count, so an edited comment never
// makes an old value look new.
func envLineValues(line string) []string {
	if strings.HasPrefix(line, "#") {
		return nil
	}
	line = strings.TrimSpace(line[len(envAssignment.FindString(line)):])
	readings := []string{line, strings.Trim(line, `"'`)}
	if line != "" && strings.ContainsRune("\"'`", rune(line[0])) {
		if end := strings.IndexByte(line[1:], line[0]); end >= 0 {
			readings = append(readings, line[1:1+end])
		}
	}
	if before, _, found := strings.Cut(line, "#"); found {
		readings = append(readings, strings.Trim(strings.TrimSpace(before), `"'`))
	}
	var out []string
	for _, r := range readings {
		// Nothing, or the padding that ends a key.
		if strings.Trim(r, `="'`) != "" && !isPEMMarker(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// valueAges says how old next's secret values are, with the secret locked. A
// value counts under any field's name, so a renamed field or a restored version
// has no new ones.
//
// since is when the oldest was first used in the secret, or nil when none was
// used before (ADR-087). rotated is whether at least one never was (ADR-089).
func (s *SecretService) valueAges(ctx context.Context, ref SecretRef, t SecretType, next SecretFields) (since *time.Time, rotated bool, err error) {
	versions, err := s.store.VersionValues(ctx, ref)
	if err != nil {
		return nil, false, err
	}
	fresh := secretValueReadings(t, next)
	values := slices.Concat(fresh...)
	if len(values) == 0 && len(versions) > 0 {
		// Nothing in it reads as a value, so nothing says it's new.
		return &versions[0].CreatedAt, false, nil
	}
	for i := range versions {
		v := &versions[i]
		fields, openErr := s.open(ref.SecretID, v.ID, v.FieldsEnc)
		// A version that can't be read may have had any of them. It mustn't
		// stop the secret from being changed.
		if since == nil && (openErr != nil || holdsAny(t, fields, values)) {
			since = &v.CreatedAt
			if v.Number == 1 && v.ValuesSince != nil {
				since = v.ValuesSince // a copy's values are older than it is
			}
		}
		if openErr == nil {
			fresh = slices.DeleteFunc(fresh, func(readings []string) bool { return holdsAny(t, fields, readings) })
		}
	}
	return since, len(fresh) > 0, nil
}

// holdsAny reports whether any of the values is in one of the fields.
func holdsAny(t SecretType, fields SecretFields, values []string) bool {
	had := func(v string) bool { return slices.Contains(values, v) }
	for name, v := range fields.Standard() {
		if slices.ContainsFunc(fieldValues(t, name, v), had) {
			return true
		}
	}
	custom, _ := fields.Custom() //nolint:errcheck // checked as the blob was opened
	return slices.ContainsFunc(custom, func(c CustomField) bool { return had(strings.TrimSpace(c.Value)) })
}
