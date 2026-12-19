package service

import (
	"slices"
	"strings"
)

// The closed vocabularies of the secret domain, each a named string type
// (the database enums), so a status can't be passed where a type is wanted
// and each set is validated in one place.

// SecretType is what kind of credential a secret holds; it decides which
// value fields it carries (secretSchemas).
type SecretType string

// Secret types.
const (
	SecretTypePassword     SecretType = "password"
	SecretTypeAPIKey       SecretType = "api_key"
	SecretTypeEnvFile      SecretType = "env_file"
	SecretTypeSSHKey       SecretType = "ssh_key"
	SecretTypeDBCredential SecretType = "db_credential"
	// SecretTypeSecureNote is text to keep safe, with nothing else to it
	// (Slice 9.2).
	SecretTypeSecureNote SecretType = "secure_note"
)

// SecretTypes lists every secret type, in display order.
var SecretTypes = []SecretType{
	SecretTypePassword, SecretTypeAPIKey, SecretTypeEnvFile, SecretTypeSSHKey, SecretTypeDBCredential,
	SecretTypeSecureNote,
}

// Valid reports whether t is a known secret type.
func (t SecretType) Valid() bool { return slices.Contains(SecretTypes, t) }

// EnvironmentTag is the environment a secret belongs to.
type EnvironmentTag string

// Environment tags.
const (
	EnvProduction  EnvironmentTag = "production"
	EnvStaging     EnvironmentTag = "staging"
	EnvDevelopment EnvironmentTag = "development"
	EnvOther       EnvironmentTag = "other"
)

// EnvironmentTags lists every environment tag, in display order.
var EnvironmentTags = []EnvironmentTag{EnvProduction, EnvStaging, EnvDevelopment, EnvOther}

// Valid reports whether e is a known environment tag.
func (e EnvironmentTag) Valid() bool { return slices.Contains(EnvironmentTags, e) }

// SecretStatus is a secret's lifecycle state. Stored statuses lag expiry by
// up to a day; EffectiveStatus gives the status as of now (ADR-034).
type SecretStatus string

// Secret statuses.
const (
	SecretStatusActive  SecretStatus = "active"
	SecretStatusExpired SecretStatus = "expired"
	SecretStatusTrashed SecretStatus = "trashed"
)

// SecretStatuses lists every secret status.
var SecretStatuses = []SecretStatus{SecretStatusActive, SecretStatusExpired, SecretStatusTrashed}

// Valid reports whether s is a known secret status.
func (s SecretStatus) Valid() bool { return slices.Contains(SecretStatuses, s) }

// oneOf renders a vocabulary for a validation message: "a, b, c".
func oneOf[T ~string](values []T) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return strings.Join(out, ", ")
}
