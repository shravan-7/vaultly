package dto

// SecretAtHandResponse is a secret as a shortcut names it (ADR-091).
type SecretAtHandResponse struct {
	ID        string `json:"id"`
	VaultID   string `json:"vaultId"`
	VaultName string `json:"vaultName"`
	Type      string `json:"type"`
	Label     string `json:"label"`
}

// SecretsAtHandResponse is GET /secrets/at-hand.
type SecretsAtHandResponse struct {
	Favorites []SecretAtHandResponse `json:"favorites"`
	Recent    []SecretAtHandResponse `json:"recent"`
}
