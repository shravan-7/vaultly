package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// RoleChangeMailer is an in-memory service.RoleChangeMailer that records
// every email instead of queueing it. To returns the ones sent to an address.
type RoleChangeMailer struct {
	mailRecorder[service.RoleChangeEmail]
}

// NewRoleChangeMailer creates an empty RoleChangeMailer.
func NewRoleChangeMailer() *RoleChangeMailer {
	return &RoleChangeMailer{mailRecorder[service.RoleChangeEmail]{to: func(e *service.RoleChangeEmail) string { return e.To }}}
}

func (m *RoleChangeMailer) SendRoleChangeEmail(_ context.Context, e *service.RoleChangeEmail) error {
	m.record(e)
	return nil
}
