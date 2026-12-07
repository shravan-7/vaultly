package dto

import "time"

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

// VaultResponse is a vault on the wire. SecretCount counts live secrets; it
// is left out of a vault the caller can't open (Access "none", ADR-044).
// AccessExpiresAt is when the caller's grant ends (granted access only;
// absent for a permanent grant).
type VaultResponse struct {
	ID              string  `json:"id"`
	WorkspaceID     string  `json:"workspaceId"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	Color           string  `json:"color"`
	SecretCount     *int    `json:"secretCount,omitempty"`
	Access          string  `json:"access"`
	AccessExpiresAt *string `json:"accessExpiresAt,omitempty"`
	CreatedBy       string  `json:"createdBy"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

// GrantVaultAccessRequest is the POST /vaults/{id}/access body (Slice 3.1).
// ExpiresAt omitted or null grants permanent access.
type GrantVaultAccessRequest struct {
	UserID    string     `json:"userId" validate:"required,uuid"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// ChangeVaultAccessRequest is the PATCH /vaults/{id}/access/{userId} body
// (Slice 3.3). ExpiresAt is required: a time extends or shortens the grant,
// null makes it permanent.
type ChangeVaultAccessRequest struct {
	ExpiresAt OptionalTime `json:"expiresAt"`
}

// VaultGrantResponse is one live grant to a vault.
type VaultGrantResponse struct {
	UserID         string  `json:"userId"`
	Email          string  `json:"email"`
	FullName       string  `json:"fullName"`
	AvatarURL      *string `json:"avatarUrl"`
	Role           string  `json:"role"`
	ExpiresAt      *string `json:"expiresAt"`
	GrantedBy      string  `json:"grantedBy"`
	GrantedByEmail string  `json:"grantedByEmail"`
	GrantedAt      string  `json:"grantedAt"`
}

// VaultAccessResponse is GET /vaults/{id}/access: the owner and admins, who
// open every vault, and the live grants.
type VaultAccessResponse struct {
	FullAccess []MemberResponse     `json:"fullAccess"`
	Grants     []VaultGrantResponse `json:"grants"`
}
