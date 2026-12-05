package dto

// CreateVaultRequest is the POST /vaults body. Color is #rrggbb; omitted, the
// default indigo is used.
type CreateVaultRequest struct {
	Name        string `json:"name" validate:"required,max=64"`
	Description string `json:"description" validate:"max=500"`
	Color       string `json:"color" validate:"omitempty,hexcolor,len=7"`
}

// UpdateVaultRequest is the PATCH /vaults/{id} body: any subset of the
// fields; omitted fields are unchanged.
type UpdateVaultRequest struct {
	Name        *string `json:"name" validate:"omitempty,max=64"`
	Description *string `json:"description" validate:"omitempty,max=500"`
	Color       *string `json:"color" validate:"omitempty,hexcolor,len=7"`
}

// VaultResponse is a vault on the wire. SecretCount counts live secrets.
type VaultResponse struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	SecretCount int    `json:"secretCount"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}
