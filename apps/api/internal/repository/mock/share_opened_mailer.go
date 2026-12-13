package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// ShareOpenedMailer is an in-memory service.ShareOpenedMailer that records
// every email instead of queueing it. To returns the ones sent to an address.
type ShareOpenedMailer struct {
	mailRecorder[service.ShareOpenedEmail]
}

// NewShareOpenedMailer creates an empty ShareOpenedMailer.
func NewShareOpenedMailer() *ShareOpenedMailer {
	return &ShareOpenedMailer{mailRecorder[service.ShareOpenedEmail]{to: func(e *service.ShareOpenedEmail) string { return e.To }}}
}

func (m *ShareOpenedMailer) SendShareOpenedEmail(_ context.Context, e *service.ShareOpenedEmail) error {
	m.record(e)
	return nil
}
