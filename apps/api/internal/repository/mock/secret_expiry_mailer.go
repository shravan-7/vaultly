package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// SecretExpiryMailer is an in-memory service.SecretExpiryMailer that records
// every email instead of queueing it. To returns the ones sent to an address.
type SecretExpiryMailer struct {
	mailRecorder[service.SecretExpiryEmail]
}

// NewSecretExpiryMailer creates an empty SecretExpiryMailer.
func NewSecretExpiryMailer() *SecretExpiryMailer {
	return &SecretExpiryMailer{mailRecorder[service.SecretExpiryEmail]{to: func(e *service.SecretExpiryEmail) string { return e.To }}}
}

func (m *SecretExpiryMailer) SendSecretExpiryEmail(_ context.Context, e *service.SecretExpiryEmail) error {
	m.record(e)
	return nil
}

// All returns every email sent, oldest first.
func (m *SecretExpiryMailer) All() []service.SecretExpiryEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]service.SecretExpiryEmail(nil), m.sent...)
}
