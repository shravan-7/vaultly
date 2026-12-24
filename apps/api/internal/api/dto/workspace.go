package dto

// CreateWorkspaceRequest is the POST /workspaces body. Slug is optional: when
// omitted the server derives one from the name. Bounds here are the wire
// guard; the service enforces the trimmed-name and slug-format rules.
type CreateWorkspaceRequest struct {
	Name string `json:"name" validate:"required,max=64"`
	Slug string `json:"slug" validate:"omitempty,min=2,max=48"`
}

// UpdateWorkspaceRequest is the PATCH /workspaces/{id} body. Only the name is
// editable in Milestone 1; the slug is an address and never changes.
type UpdateWorkspaceRequest struct {
	Name string `json:"name" validate:"required,max=64"`
}

// WorkspaceResponse is a workspace as the caller sees it. Role is the caller's
// role there, from their membership (ADR-041). The counts are live (non-deleted)
// vaults and secrets.
type WorkspaceResponse struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Type        string  `json:"type"`
	Role        string  `json:"role"`
	OwnerID     string  `json:"ownerId"`
	LogoURL     *string `json:"logoUrl"`
	VaultCount  int     `json:"vaultCount"`
	SecretCount int     `json:"secretCount"`
	// MemberCount is in GET /workspaces only.
	MemberCount *int   `json:"memberCount,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	// IPAllowed: the caller can use it from the address they're at (Slice
	// 12.3).
	IPAllowed bool `json:"ipAllowed"`
	// DeletedAt is set in GET /workspaces/deleted only.
	DeletedAt *string `json:"deletedAt,omitempty"`
}

// IPAllowlistRequest is the PUT /workspaces/{id}/ip-allowlist body. Both are
// needed: an empty list is "anywhere", which mustn't happen by leaving one
// out.
type IPAllowlistRequest struct {
	People          *[]string `json:"people" validate:"required"`
	ServiceAccounts *[]string `json:"serviceAccounts" validate:"required"`
}

// IPAllowlistResponse is where a workspace may be used from, and the
// caller's own address as the server sees it.
type IPAllowlistResponse struct {
	People          []string `json:"people"`
	ServiceAccounts []string `json:"serviceAccounts"`
	YourIP          string   `json:"yourIp"`
}

// UpdateMemberRoleRequest is the PATCH /workspaces/{id}/members/{uid}/role
// body (Slice 2.6).
type UpdateMemberRoleRequest struct {
	Role string `json:"role"`
}

// TransferOwnershipRequest is the POST /workspaces/{id}/transfer body
// (Slice 2.7): the admin to hand the workspace to, and the owner's password.
type TransferOwnershipRequest struct {
	UserID   string `json:"userId"`
	Password string `json:"password"`
}

// MemberResponse is one live member of a workspace (GET
// /workspaces/{id}/members).
type MemberResponse struct {
	UserID    string  `json:"userId"`
	Email     string  `json:"email"`
	FullName  string  `json:"fullName"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
	JoinedAt  string  `json:"joinedAt"`
	// TwoFactorEnabled: they have a second factor on (Slice 4.5).
	TwoFactorEnabled bool `json:"twoFactorEnabled"`
	// LastActiveAt and Groups are for those who manage members; absent for
	// anyone else.
	LastActiveAt *string   `json:"lastActiveAt,omitempty"`
	Groups       *[]string `json:"groups,omitempty"`
}

// MemberRoleChangedResponse is the member after a role change. When they
// were made an admin without a second factor, TwoFactorRequired tells the
// promoter they can't act as one until they turn it on (Slice 4.5).
type MemberRoleChangedResponse struct {
	MemberResponse
	TwoFactorRequired bool `json:"twoFactorRequired"`
}
