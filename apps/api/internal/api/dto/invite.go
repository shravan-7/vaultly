package dto

// CreateInviteRequest is the POST /workspaces/{id}/invites body. The service
// checks the address format and which roles the caller may grant.
type CreateInviteRequest struct {
	Email string `json:"email" validate:"required,max=254"`
	Role  string `json:"role" validate:"required"`
	// VaultIDs are the vaults the person can open as soon as they join, for
	// AccessDays days, or until revoked without it (ADR-087).
	VaultIDs   []string `json:"vaultIds" validate:"omitempty,dive,uuid"`
	AccessDays *int     `json:"accessDays"`
}

// InviteVaultResponse is a vault an invite opens.
type InviteVaultResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// InviteResponse is an open invite as the members page lists it. The token
// is never returned: it travels only in the email.
type InviteResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	InvitedBy   string `json:"invitedBy"`
	InviterName string `json:"inviterName"`
	ExpiresAt   string `json:"expiresAt"`
	Expired     bool   `json:"expired"`
	CreatedAt   string `json:"createdAt"`
	// Vaults the person can open as they join, for AccessDays days (null:
	// until revoked).
	Vaults     []InviteVaultResponse `json:"vaults"`
	AccessDays *int                  `json:"accessDays"`
}

// InviteTokenRequest names an invite (POST /invites/inspect,
// /invites/accept): by its link's token, in the body and never the path so
// access logs never see it, or by its id, from a notification (Slice 10.1).
// The token wins if both are sent.
type InviteTokenRequest struct {
	Token    string `json:"token" validate:"required_without=InviteID,max=256"`
	InviteID string `json:"inviteId" validate:"omitempty,uuid"`
}

// InviteViewResponse is what an invitee is shown before accepting.
type InviteViewResponse struct {
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	InviterName   string `json:"inviterName"`
	Role          string `json:"role"`
	ExpiresAt     string `json:"expiresAt"`
	MaskedEmail   string `json:"maskedEmail"`
	ForYou        bool   `json:"forYou"`
}

// AcceptInviteResponse names the workspace just joined and the role there.
type AcceptInviteResponse struct {
	WorkspaceID string `json:"workspaceId"`
	Role        string `json:"role"`
}
