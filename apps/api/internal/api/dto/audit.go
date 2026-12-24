package dto

import (
	"encoding/json"

	"github.com/shravan-7/vaultly/pkg/pagination"
)

// AuditLogResponse is one audit log entry. ActorID is null for system
// events (actorEmail "system").
type AuditLogResponse struct {
	ID            string          `json:"id"`
	ActorID       *string         `json:"actorId"`
	ActorEmail    string          `json:"actorEmail"`
	Action        string          `json:"action"`
	ResourceType  string          `json:"resourceType"`
	ResourceID    *string         `json:"resourceId"`
	ResourceLabel string          `json:"resourceLabel"`
	IPAddress     string          `json:"ipAddress"`
	UserAgent     string          `json:"userAgent"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     string          `json:"createdAt"`
}

// AuditActorResponse is someone who appears in the log.
type AuditActorResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// KnownSecretResponse is a secret whose value someone has had (ADR-087).
type KnownSecretResponse struct {
	ID        string `json:"id"`
	VaultID   string `json:"vaultId"`
	VaultName string `json:"vaultName"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	// Trashed: the secret is in the trash.
	Trashed bool `json:"trashed"`
	// KnownAt is the last time they opened, wrote or exported it.
	KnownAt string `json:"knownAt"`
	// Changed: someone else has given it a new value since.
	// VaultTrashed: its whole vault is in the trash, so it has no page.
	VaultTrashed bool `json:"vaultTrashed"`
	// MarkedDone: someone said there is nothing left to change.
	MarkedDone bool `json:"markedDone"`
	Changed    bool `json:"changed"`
}

// KnownSecretsMeta is the page's meta, with how many still have the value
// the person had.
type KnownSecretsMeta struct {
	pagination.Meta
	ToChange int `json:"toChange"`
}

// CursorMeta is cursor-pagination meta (API_SPEC §1). Every field is always
// present.
type CursorMeta struct {
	NextCursor string `json:"nextCursor"`
	HasMore    bool   `json:"hasMore"`
	Limit      int    `json:"limit"`
}
