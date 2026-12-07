package dto

import "time"

// CreateAccessRequestRequest is the POST /access-requests body (Slice 3.2).
type CreateAccessRequestRequest struct {
	VaultID string `json:"vaultId" validate:"required,uuid"`
	Message string `json:"message"`
}

// ApproveAccessRequestRequest is the POST /access-requests/{id}/approve
// body. ExpiresAt omitted or null approves permanently.
type ApproveAccessRequestRequest struct {
	ExpiresAt *time.Time `json:"expiresAt"`
}

// RejectAccessRequestRequest is the POST /access-requests/{id}/reject body.
type RejectAccessRequestRequest struct {
	Reason string `json:"reason"`
}

// AccessRequestResponse is one access request on the wire.
type AccessRequestResponse struct {
	ID              string  `json:"id"`
	VaultID         string  `json:"vaultId"`
	VaultName       string  `json:"vaultName"`
	RequesterID     string  `json:"requesterId"`
	RequesterEmail  string  `json:"requesterEmail"`
	RequesterName   string  `json:"requesterName"`
	Message         string  `json:"message"`
	Status          string  `json:"status"`
	ReviewedBy      *string `json:"reviewedBy"`
	ReviewerEmail   string  `json:"reviewerEmail"`
	ReviewedAt      *string `json:"reviewedAt"`
	GrantExpiresAt  *string `json:"grantExpiresAt"`
	RejectionReason string  `json:"rejectionReason"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}
