package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// AccessRequestMailer is an in-memory service.AccessRequestMailer that records every
// email instead of queueing it. To returns the ones sent to an address.
type AccessRequestMailer struct {
	mailRecorder[service.AccessRequestEmail]
}

// NewAccessRequestMailer creates an empty AccessRequestMailer.
func NewAccessRequestMailer() *AccessRequestMailer {
	return &AccessRequestMailer{mailRecorder[service.AccessRequestEmail]{to: func(e *service.AccessRequestEmail) string { return e.To }}}
}

func (m *AccessRequestMailer) SendAccessRequestEmail(_ context.Context, e *service.AccessRequestEmail) error {
	m.record(e)
	return nil
}
