package service

import (
	"context"
	"net/netip"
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
	plainPort     = regexp.MustCompile(`^\d{1,5}$`)
	plainDatabase = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$-]{0,62}$`)
	plainWord     = regexp.MustCompile(`^[A-Za-z][A-Za-z_-]{0,31}$`)
	hostLabel     = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
	// A name without a dot is one on a local network. Those are short and in
	// lower case; keys and tokens rarely are.
	localHost     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	publicKeyLine = regexp.MustCompile(`^(ssh|ecdsa|sk-ssh|sk-ecdsa)-[A-Za-z0-9@.-]+ [A-Za-z0-9+/=]+( [^\r\n]*)?$`)
)

// plainPathParts are the parts of a sign-in page's path. Any other path may
// open something by itself: a webhook's does, and an invitation's.
var plainPathParts = map[string]bool{
	"": true, "account": true, "accounts": true, "admin": true, "app": true, "auth": true, "console": true,
	"dashboard": true, "en": true, "home": true, "index.html": true, "index.php": true, "log-in": true,
	"login": true, "portal": true, "session": true, "sessions": true, "settings": true, "sign-in": true,
	"sign_in": true, "signin": true, "sso": true, "ui": true, "user": true, "users": true, "web": true,
	"wp-admin": true, "wp-login.php": true,
}

// looksPlain reports whether the value is only what its field is for. What
// doesn't look like it stays hidden: it may carry a password or a token.
func looksPlain(name, value string) bool {
	value = strings.TrimSpace(value)
	switch name {
	case fieldHost:
		return isPlainHost(value)
	case fieldPort:
		return plainPort.MatchString(value)
	case fieldDatabase:
		return plainDatabase.MatchString(value)
	case fieldSSLMode:
		return plainWord.MatchString(value)
	case fieldPublicKey:
		return publicKeyLine.MatchString(value)
	case fieldURL:
		return isPlainAddress(value)
	default: // a username, a service, an environment: one line, and no address
		return !strings.ContainsAny(value, "\r\n") && !strings.Contains(value, "://")
	}
}

// isPlainHost reports whether the value is an IP address or a host's name, with
// or without a port.
func isPlainHost(value string) bool {
	if _, err := netip.ParseAddr(value); err == nil {
		return true
	}
	if _, err := netip.ParseAddrPort(value); err == nil {
		return true
	}
	host, port, found := strings.Cut(value, ":")
	if found && !plainPort.MatchString(port) {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) == 1 {
		return localHost.MatchString(host)
	}
	return len(host) <= 253 && !slices.ContainsFunc(labels, func(l string) bool { return !hostLabel.MatchString(l) })
}

// isPlainAddress reports whether a web address is only a place. A user, a
// query or a fragment may hold a password, and so may a path, but for a sign-in
// page's.
func isPlainAddress(address string) bool {
	if rest, ok := strings.CutPrefix(address, "https://"); ok {
		address = rest
	} else if rest, ok := strings.CutPrefix(address, "http://"); ok {
		address = rest
	}
	host, path, _ := strings.Cut(address, "/")
	if !isPlainHost(host) {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if !plainPathParts[strings.ToLower(part)] {
			return false
		}
	}
	return true
}
