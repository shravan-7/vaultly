package service

import (
	"context"
	"net/url"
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
		if slices.Contains(schema.plain, name) && (name != fieldURL || opensNothing(value)) {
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

// opensNothing reports whether an address is only a place: a web address, or a
// bare host and path. One with a user, a query or a fragment may carry a
// password or a token.
func opensNothing(address string) bool {
	if strings.ContainsAny(address, "@?#") {
		return false
	}
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	return u.Scheme == "" || u.Scheme == "http" || u.Scheme == "https"
}
