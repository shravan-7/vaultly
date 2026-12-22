package dto

import "github.com/shravan-7/vaultly/pkg/pagination"

// NotificationResponse is one of the caller's notifications (Slice 10.1).
// Which of data's fields are set depends on kind. Workspace is null for one
// about the account itself.
type NotificationResponse struct {
	ID        string                 `json:"id"`
	Kind      string                 `json:"kind"`
	Workspace *NotificationWorkspace `json:"workspace"`
	Data      any                    `json:"data"`
	CreatedAt string                 `json:"createdAt"`
	ReadAt    *string                `json:"readAt"`
}

// NotificationWorkspace names the workspace a notification is about.
type NotificationWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// NotificationMeta is the list's paging, and how many are unread in all.
type NotificationMeta struct {
	pagination.Meta
	Unread int `json:"unread"`
}

// NotificationPreferenceResponse is whether a kind also comes by email.
// Required: that email can't be turned off.
type NotificationPreferenceResponse struct {
	Kind     string `json:"kind"`
	Email    bool   `json:"email"`
	Required bool   `json:"required"`
}

// NotificationPreferenceRequest is the PUT /users/me/notification-preferences
// body: one kind's choice.
type NotificationPreferenceRequest struct {
	Kind  string `json:"kind" validate:"required,max=64"`
	Email *bool  `json:"email" validate:"required"`
}
