package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// SecretReceivedMailer is an in-memory service.SecretReceivedMailer that
// records every email instead of queueing it.
type SecretReceivedMailer struct {
	mailRecorder[service.SecretReceivedEmail]
}

// NewSecretReceivedMailer creates an empty SecretReceivedMailer.
func NewSecretReceivedMailer() *SecretReceivedMailer {
	return &SecretReceivedMailer{mailRecorder[service.SecretReceivedEmail]{to: func(e *service.SecretReceivedEmail) string { return e.To }}}
}

// SendSecretReceivedEmail records e.
func (m *SecretReceivedMailer) SendSecretReceivedEmail(_ context.Context, e *service.SecretReceivedEmail) error {
	m.record(e)
	return nil
}
