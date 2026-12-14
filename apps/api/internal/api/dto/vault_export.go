package dto

// CreateVaultExportRequest asks for an export (Slice 6.6).
type CreateVaultExportRequest struct {
	// Format is "zip" (an AES-256 encrypted ZIP of every secret) or "env"
	// (a .env file of API keys and environment files).
	Format string `json:"format" validate:"required,oneof=zip env"`
}

// VaultExportResponse is one export request.
type VaultExportResponse struct {
	ID          string  `json:"id"`
	VaultID     string  `json:"vaultId"`
	Format      string  `json:"format"`
	Status      string  `json:"status"` // pending | ready | failed
	FileName    *string `json:"fileName"`
	SizeBytes   *int64  `json:"sizeBytes"`
	SecretCount *int    `json:"secretCount"`
	CreatedAt   string  `json:"createdAt"`
	ReadyAt     *string `json:"readyAt"`
	ExpiresAt   string  `json:"expiresAt"`
}

// VaultExportLinkResponse is a download link valid until expiresAt. One of
// url (presigned, S3 storage) and path (an API path, local storage) is set.
type VaultExportLinkResponse struct {
	URL       *string `json:"url"`
	Path      *string `json:"path"`
	FileName  string  `json:"fileName"`
	ExpiresAt string  `json:"expiresAt"`
}
