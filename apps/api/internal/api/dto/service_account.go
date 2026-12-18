package dto

import "time"

// CreateServiceAccountRequest is the POST /service-accounts body (Slice
// 8.1). Role is "member" (reveal and write) or "reader" (reveal only).
type CreateServiceAccountRequest struct {
	Name string `json:"name" validate:"required,max=100"`
	Role string `json:"role" validate:"required,oneof=member reader"`
}

// UpdateServiceAccountRequest is the PATCH /service-accounts/{id} body: a
// new name, role, or both.
type UpdateServiceAccountRequest struct {
	Name *string `json:"name" validate:"omitempty,max=100"`
	Role *string `json:"role" validate:"omitempty,oneof=member reader"`
}

// ServiceAccountResponse is a service account on the wire.
type ServiceAccountResponse struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Role          string  `json:"role"`
	LiveTokens    int     `json:"liveTokens"`
	VaultGrants   int     `json:"vaultGrants"`
	LastUsedAt    *string `json:"lastUsedAt"`
	CreatedByName string  `json:"createdByName"`
	CreatedAt     string  `json:"createdAt"`
}

// ServiceAccountDetailResponse is an account with every token it has had.
type ServiceAccountDetailResponse struct {
	ServiceAccountResponse
	Tokens []ServiceTokenResponse `json:"tokens"`
}

// CreateServiceTokenRequest is the POST /service-accounts/{id}/tokens body.
// ExpiresAt omitted or null: the token doesn't expire.
type CreateServiceTokenRequest struct {
	Name      string     `json:"name" validate:"required,max=100"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// ServiceTokenResponse is a token without its value. Prefix is its first
// characters, to tell tokens apart.
type ServiceTokenResponse struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Prefix        string  `json:"prefix"`
	ExpiresAt     *string `json:"expiresAt"`
	LastUsedAt    *string `json:"lastUsedAt"`
	RevokedAt     *string `json:"revokedAt"`
	CreatedByName string  `json:"createdByName"`
	CreatedAt     string  `json:"createdAt"`
}

// CreatedServiceTokenResponse is a new token with its value: the only time
// the value is ever returned.
type CreatedServiceTokenResponse struct {
	ServiceTokenResponse
	Token string `json:"token"`
}
