package mock

import (
	"context"
	"sync"

	"github.com/shravan-7/vaultly/internal/service"
)

// AccessRequestMailer is an in-memory service.AccessRequestMailer that
// records every email instead of queueing it.
type AccessRequestMailer struct {
	mu   sync.Mutex
	sent []service.AccessRequestEmail
}

// NewAccessRequestMailer creates an empty AccessRequestMailer.
func NewAccessRequestMailer() *AccessRequestMailer { return &AccessRequestMailer{} }

func (m *AccessRequestMailer) SendAccessRequestEmail(_ context.Context, e *service.AccessRequestEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, *e)
	return nil
}

// To returns every email sent to `to`, oldest first.
func (m *AccessRequestMailer) To(to string) []service.AccessRequestEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []service.AccessRequestEmail
	for i := range m.sent {
		if m.sent[i].To == to {
			out = append(out, m.sent[i])
		}
	}
	return out
}
