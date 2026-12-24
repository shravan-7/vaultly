package dto

// GroupNameRequest is the body of POST /groups and PATCH /groups/{id}.
type GroupNameRequest struct {
	Name string `json:"name" validate:"required,max=64"`
}

// GroupResponse is a group, with how many people and vaults are in it.
type GroupResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
	VaultCount  int    `json:"vaultCount"`
	CreatedAt   string `json:"createdAt"`
}

// GroupMemberResponse is someone in a group.
type GroupMemberResponse struct {
	UserID    string  `json:"userId"`
	Email     string  `json:"email"`
	FullName  string  `json:"fullName"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
	AddedAt   string  `json:"addedAt"`
}

// GroupVaultResponse is a vault a group opens.
type GroupVaultResponse struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	AddedAt string `json:"addedAt"`
}

// GroupDetailResponse is GET /groups/{id}.
type GroupDetailResponse struct {
	GroupResponse
	Members []GroupMemberResponse `json:"members"`
	Vaults  []GroupVaultResponse  `json:"vaults"`
}
