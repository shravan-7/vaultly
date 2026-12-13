package dto

import "encoding/json"

// SavedFilterResponse is one of the caller's saved filters. VaultID is null
// for a workspace-search filter; Filters is the secret list's filters (Slice
// 5.4): q, types, environments, statuses, tags, tagMatch.
type SavedFilterResponse struct {
	ID        string          `json:"id"`
	VaultID   *string         `json:"vaultId"`
	Name      string          `json:"name"`
	Filters   json.RawMessage `json:"filters"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

// CreateSavedFilterRequest is the POST /saved-filters body. Filters is
// checked against the filter schema by the service.
type CreateSavedFilterRequest struct {
	VaultID *string         `json:"vaultId" validate:"omitempty,uuid"`
	Name    string          `json:"name" validate:"required,max=200"`
	Filters json.RawMessage `json:"filters" validate:"required"`
}

// UpdateSavedFilterRequest is the PATCH /saved-filters/{id} body: a new name,
// new filters, or both.
type UpdateSavedFilterRequest struct {
	Name    *string         `json:"name" validate:"omitempty,max=200"`
	Filters json.RawMessage `json:"filters"`
}
