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
	// Pinned, PeopleCount, ExpiringCount and ChangedAt are set in GET /vaults
	// only (ADR-096); PeopleCount for owners and admins.
	Pinned        *bool   `json:"pinned,omitempty"`
	PeopleCount   *int    `json:"peopleCount,omitempty"`
	ExpiringCount *int    `json:"expiringCount,omitempty"`
	ChangedAt     *string `json:"changedAt,omitempty"`
	// DeletedAt is set in GET /vaults/deleted only.
	DeletedAt *string `json:"deletedAt,omitempty"`
}

// GrantVaultAccessRequest is the POST /vaults/{id}/access body (Slice 3.1).
// ExpiresAt omitted or null grants permanent access.
type GrantVaultAccessRequest struct {
	UserID    string     `json:"userId" validate:"required,uuid"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// GrantManyRequest is the POST /vault-access body: every person gets every
// vault, until ExpiresAt or (null) permanently.
type GrantManyRequest struct {
	UserIDs   []string   `json:"userIds" validate:"required,min=1,max=50,dive,uuid"`
	VaultIDs  []string   `json:"vaultIds" validate:"required,min=1,max=20,dive,uuid"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// GrantManyResponse counts pairs of a person and a vault.
type GrantManyResponse struct {
	Granted int `json:"granted"`
	Already int `json:"already"`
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
	// Group is the group the grant came through (ADR-090), null for the
	// person's own.
	Group *GrantGroupResponse `json:"group"`
}

// GrantGroupResponse names the group a grant came through.
type GrantGroupResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GrantOverviewResponse is one live grant in the access overview (Slice
// 3.4): the grant, its vault, and the request that made it, if any.
type GrantOverviewResponse struct {
	VaultGrantResponse
	VaultID         string  `json:"vaultId"`
	VaultName       string  `json:"vaultName"`
	AccessRequestID *string `json:"accessRequestId"`
}

// VaultAccessOverviewResponse is GET /vault-access: who opens every vault
// by role, and a page of the live grants.
type VaultAccessOverviewResponse struct {
	FullAccess []MemberResponse        `json:"fullAccess"`
	Grants     []GrantOverviewResponse `json:"grants"`
}

// MyAccessResponse is GET /vault-access/mine: every vault (an owner or
// admin), or the caller's live grants.
type MyAccessResponse struct {
	FullAccess bool                    `json:"fullAccess"`
	Grants     []GrantOverviewResponse `json:"grants"`
}

// VaultAccessResponse is GET /vaults/{id}/access: the owner and admins, who
// open every vault, and the live grants.
type VaultAccessResponse struct {
	FullAccess []MemberResponse     `json:"fullAccess"`
	Grants     []VaultGrantResponse `json:"grants"`
}
