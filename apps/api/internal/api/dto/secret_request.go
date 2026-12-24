package dto

// CreateSecretRequestRequest is the body of POST /vaults/{id}/secret-requests
// (ADR-092).
type CreateSecretRequestRequest struct {
	Type    string `json:"type" validate:"required"`
	Label   string `json:"label" validate:"required"`
	Message string `json:"message"`
	TTL     string `json:"ttl" validate:"required"`
}

// SecretRequestResponse is a request that's waiting for its secret.
type SecretRequestResponse struct {
	ID        string `json:"id"`
	VaultID   string `json:"vaultId"`
	VaultName string `json:"vaultName"`
	Type      string `json:"type"`
	Label     string `json:"label"`
	Message   string `json:"message"`
	AskedBy   string `json:"askedBy"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

// CreatedSecretRequestResponse is a new request's link, given once.
type CreatedSecretRequestResponse struct {
	ID        string `json:"id"`
	Token     string `json:"token"`
	Path      string `json:"path"`
	ExpiresAt string `json:"expiresAt"`
}

// PublicSecretRequestResponse is what someone with the link sees.
type PublicSecretRequestResponse struct {
	Type          string `json:"type"`
	Label         string `json:"label"`
	Message       string `json:"message"`
	AskedBy       string `json:"askedBy"`
	WorkspaceName string `json:"workspaceName"`
	ExpiresAt     string `json:"expiresAt"`
}

// AnswerSecretRequestRequest is the body of POST /secret-request.
type AnswerSecretRequestRequest struct {
	Fields map[string]string `json:"fields" validate:"required"`
}
