package dto

// DeleteFromTrashRequest is the POST /trash/delete body: at least one of
// either.
type DeleteFromTrashRequest struct {
	SecretIDs []string `json:"secretIds" validate:"required_without=VaultIDs,max=100,dive,uuid"`
	VaultIDs  []string `json:"vaultIds" validate:"required_without=SecretIDs,max=100,dive,uuid"`
}

// DeleteFromTrashResponse counts what went.
type DeleteFromTrashResponse struct {
	Deleted int `json:"deleted"`
}
