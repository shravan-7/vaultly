package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

// OutlineField is a filled-in field of a secret, as shown before the secret is
// revealed. Value is nil when it's hidden.
type OutlineField struct {
	Name   string
	Custom bool
	Value  *string
}

// Outline is which fields of the secret's current version are filled in, with
// the values of those that aren't secret: whose login it is, which host
// (ADR-103). It's for whoever may reveal the secret, and isn't recorded, as it
// gives away nothing that has to change when they leave.
func (s *SecretService) Outline(ctx context.Context, ref SecretRef) ([]OutlineField, error) {
	if _, err := requirePermission(ctx, ref.WorkspaceID, PermRevealSecrets); err != nil {
		return nil, err
	}
	secret, err := s.Get(ctx, ref)
	if err != nil {
		return nil, err
	}
	version, err := s.store.CurrentVersion(ctx, ref)
	if err != nil {
		return nil, err
	}
	fields, err := s.open(ref.SecretID, version.ID, version.FieldsEnc)
	if err != nil {
		return nil, err
	}
	return outline(secret.Type, fields)
}

// outline lists the type's own fields in their order, then the custom ones by
// name only: nobody said what those hold.
func outline(t SecretType, fields SecretFields) ([]OutlineField, error) {
	schema := secretSchemas[t]
	out := []OutlineField{}
	for _, name := range schema.fields {
		value := fields[name]
		if value == "" {
			continue
		}
		f := OutlineField{Name: name}
		if slices.Contains(schema.plain, name) && looksPlain(name, value) {
			f.Value = &value
		}
		out = append(out, f)
	}
	custom, err := fields.Custom()
	if err != nil {
		return nil, err
	}
	for i := range custom {
		if custom[i].Value != "" {
			out = append(out, OutlineField{Name: custom[i].Name, Custom: true})
		}
	}
	return out, nil
}

// What each kind of field looks like when it holds only what it's for. People
// paste whole addresses, password and all, where a host should go.
var (
	plainHost     = regexp.MustCompile(`^(\[[0-9A-Fa-f:.]+\]|[0-9A-Fa-f:]*:[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*|[A-Za-z0-9]([A-Za-z0-9._-]{0,252}))(:[0-9]{1,5})?$`)
	plainPort     = regexp.MustCompile(`^[0-9]{1,5}$`)
	plainName     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.$ -]{0,127}$`)
	plainWord     = regexp.MustCompile(`^[A-Za-z][A-Za-z_-]{0,31}$`)
	plainPathPart = regexp.MustCompile(`^([A-Z]?[a-z]{1,15}|v?[0-9]{1,3})([._-]([A-Z]?[a-z]{1,15}|v?[0-9]{1,3})){0,4}$`)
	publicKeyLine = regexp.MustCompile(`^(ssh|ecdsa|sk-ssh|sk-ecdsa)-[A-Za-z0-9@.-]+ [A-Za-z0-9+/=]+( [^\r\n]*)?$`)
)

// looksPlain reports whether the value is only what its field is for. What
// doesn't look like it stays hidden: it may carry a password or a token.
func looksPlain(name, value string) bool {
	value = strings.TrimSpace(value)
	switch name {
	case fieldHost:
		return plainHost.MatchString(value)
	case "port":
		return plainPort.MatchString(value)
	case "database":
		return plainName.MatchString(value)
	case "sslMode":
		return plainWord.MatchString(value)
	case "publicKey":
		return publicKeyLine.MatchString(value)
	case fieldURL:
		return isPlainAddress(value)
	default: // a username, a service, an environment: one line, and no address
		return !strings.ContainsAny(value, "\r\n") && !strings.Contains(value, "://")
	}
}

// isPlainAddress reports whether a web address is only a place. A user, a
// query or a fragment may hold a password, and so may the path: a webhook's or
// an invitation's address opens something by itself. So the path may only be
// made of words and short numbers.
func isPlainAddress(address string) bool {
	if rest, ok := strings.CutPrefix(address, "https://"); ok {
		address = rest
	} else if rest, ok := strings.CutPrefix(address, "http://"); ok {
		address = rest
	}
	host, path, _ := strings.Cut(address, "/")
	if !plainHost.MatchString(host) {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part != "" && !plainPathPart.MatchString(part) {
			return false
		}
	}
	return true
}
