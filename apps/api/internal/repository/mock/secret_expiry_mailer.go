package mock

import (
	"context"
	"slices"

	"github.com/shravan-7/vaultly/internal/service"
)

// SecretExpiryMailer is an in-memory service.SecretExpiryMailer that records
// every email instead of queueing it. To returns the ones sent to an address.
type SecretExpiryMailer struct {
	mailRecorder[service.SecretExpiryEmail]
	rotations []service.SecretExpiryEmail
}

// NewSecretExpiryMailer creates an empty SecretExpiryMailer.
func NewSecretExpiryMailer() *SecretExpiryMailer {
	return &SecretExpiryMailer{mailRecorder: mailRecorder[service.SecretExpiryEmail]{to: func(e *service.SecretExpiryEmail) string { return e.To }}}
}

func (m *SecretExpiryMailer) SendSecretExpiryEmail(_ context.Context, e *service.SecretExpiryEmail) error {
	m.record(e)
	return nil
}

// SendSecretRotationEmail records a reminder to change a secret.
func (m *SecretExpiryMailer) SendSecretRotationEmail(_ context.Context, e *service.SecretExpiryEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rotations = append(m.rotations, *e)
	return nil
}

// Rotations returns every reminder sent, oldest first.
func (m *SecretExpiryMailer) Rotations() []service.SecretExpiryEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.rotations)
}

// All returns every email sent, oldest first.
func (m *SecretExpiryMailer) All() []service.SecretExpiryEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]service.SecretExpiryEmail(nil), m.sent...)
}
