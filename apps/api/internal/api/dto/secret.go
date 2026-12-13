package dto

import (
	"bytes"
	"encoding/json"
	"time"
)

// CreateSecretRequest is the POST /vaults/{id}/secrets body. Fields holds the
// type-specific values (DATABASE_SCHEMA §4.10); the service checks them
// against the type's schema.
type CreateSecretRequest struct {
	Type           string            `json:"type" validate:"required"`
	Label          string            `json:"label" validate:"required,max=128"`
	Description    string            `json:"description" validate:"max=1000"`
	Tags           []string          `json:"tags" validate:"max=20"`
	EnvironmentTag string            `json:"environmentTag"`
	ExpiresAt      *time.Time        `json:"expiresAt"`
	Fields         map[string]string `json:"fields" validate:"required"`
}

// UpdateSecretRequest is the PATCH body: any subset. Omitted fields are
// unchanged; `"expiresAt": null` clears the expiry. Fields, when present,
// replace the values (a new version if they differ).
type UpdateSecretRequest struct {
	Label          *string           `json:"label" validate:"omitempty,max=128"`
	Description    *string           `json:"description" validate:"omitempty,max=1000"`
	Tags           *[]string         `json:"tags" validate:"omitempty,max=20"`
	EnvironmentTag *string           `json:"environmentTag"`
	ExpiresAt      OptionalTime      `json:"expiresAt"`
	Fields         map[string]string `json:"fields"`
}

// Empty reports whether the patch changes nothing.
func (r *UpdateSecretRequest) Empty() bool {
	return r.Label == nil && r.Description == nil && r.Tags == nil && r.EnvironmentTag == nil &&
		!r.ExpiresAt.Set && r.Fields == nil
}

// OptionalTime tells an absent JSON field (Set false) from an explicit null
// (Set true, Value nil) and a timestamp (Set true, Value non-nil).
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

// UnmarshalJSON is only called when the key is present.
func (o *OptionalTime) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(data, []byte("null")) {
		o.Value = nil
		return nil
	}
	var t time.Time
	if err := json.Unmarshal(data, &t); err != nil {
		return err
	}
	o.Value = &t
	return nil
}

// SecretResponse is a secret on the wire. Fields is null unless the request
// asked to reveal; list responses never carry it.
type SecretResponse struct {
	ID             string   `json:"id"`
	VaultID        string   `json:"vaultId"`
	WorkspaceID    string   `json:"workspaceId"`
	Type           string   `json:"type"`
	Label          string   `json:"label"`
	Description    string   `json:"description"`
	Tags           []string `json:"tags"`
	EnvironmentTag string   `json:"environmentTag"`
	Status         string   `json:"status"`
	ExpiresAt      *string  `json:"expiresAt"`
	// ExpiringSoon: active and expiring within 7 days (Slice 5.3).
	ExpiringSoon         bool              `json:"expiringSoon"`
	CurrentVersionNumber int               `json:"currentVersionNumber"`
	Fields               map[string]string `json:"fields"`
	CreatedBy            string            `json:"createdBy"`
	CreatedAt            string            `json:"createdAt"`
	UpdatedAt            string            `json:"updatedAt"`
}

// SecretSearchResponse is a secret found across vaults, with its vault's name.
type SecretSearchResponse struct {
	SecretResponse
	VaultName string `json:"vaultName"`
}

// ExtendSecretRequest is the POST .../secrets/{sid}/extend body.
type ExtendSecretRequest struct {
	Days int `json:"days" validate:"required,oneof=30 90 365"`
}

// ExpiringSecretResponse is a secret about to expire, for the dashboard.
type ExpiringSecretResponse struct {
	ID        string `json:"id"`
	VaultID   string `json:"vaultId"`
	VaultName string `json:"vaultName"`
	Type      string `json:"type"`
	Label     string `json:"label"`
	ExpiresAt string `json:"expiresAt"`
}

// SecretVersionResponse is one version in a secret's history. Fields is null
// unless the request asked to reveal that version.
type SecretVersionResponse struct {
	ID             string            `json:"id"`
	SecretID       string            `json:"secretId"`
	VersionNumber  int               `json:"versionNumber"`
	VersionLabel   *string           `json:"versionLabel"`
	IsCurrent      bool              `json:"isCurrent"`
	Fields         map[string]string `json:"fields"`
	CreatedBy      string            `json:"createdBy"`
	CreatedByEmail string            `json:"createdByEmail"`
	CreatedAt      string            `json:"createdAt"`
	// RestoredFromVersionID and RestoredFromVersionNumber name the version
	// a restore copied; null for a version made by an edit (Slice 5.6).
	RestoredFromVersionID     *string `json:"restoredFromVersionId"`
	RestoredFromVersionNumber *int    `json:"restoredFromVersionNumber"`
}

// FieldDiffResponse is one field's difference between two versions. From and
// To are null unless the comparison revealed values.
type FieldDiffResponse struct {
	Name   string  `json:"name"`
	Status string  `json:"status"`
	From   *string `json:"from"`
	To     *string `json:"to"`
}

// VersionComparisonResponse is GET …/versions/compare.
type VersionComparisonResponse struct {
	From     SecretVersionResponse `json:"from"`
	To       SecretVersionResponse `json:"to"`
	Revealed bool                  `json:"revealed"`
	Fields   []FieldDiffResponse   `json:"fields"`
}

// RestoreChangeResponse is a field a restore would change.
type RestoreChangeResponse struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// RestorePreviewResponse is GET …/versions/{vid}/restore-preview: field
// names only, never values.
type RestorePreviewResponse struct {
	Source  SecretVersionResponse   `json:"source"`
	Current SecretVersionResponse   `json:"current"`
	Changes []RestoreChangeResponse `json:"changes"`
}

// SetVersionLabelRequest is the PATCH …/versions/{vid}/label body; an empty
// label clears it.
type SetVersionLabelRequest struct {
	VersionLabel string `json:"versionLabel" validate:"max=64"`
}

// RestoreVersionResponse reports the new current version a restore created.
type RestoreVersionResponse struct {
	Message          string         `json:"message"`
	NewVersionNumber int            `json:"newVersionNumber"`
	Secret           SecretResponse `json:"secret"`
}

// TagResponse is a tag in use and how many secrets carry it.
type TagResponse struct {
	Tag         string `json:"tag"`
	SecretCount int    `json:"secretCount"`
}
