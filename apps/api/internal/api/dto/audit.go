package dto

import "encoding/json"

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

// CursorMeta is cursor-pagination meta (API_SPEC §1). Every field is always
// present.
type CursorMeta struct {
	NextCursor string `json:"nextCursor"`
	HasMore    bool   `json:"hasMore"`
	Limit      int    `json:"limit"`
}
