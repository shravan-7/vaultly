package mock

import (
	"context"
	"sync"

	"github.com/shravan-7/vaultly/internal/service"
)

// InviteMailer is an in-memory service.InviteMailer that records every
// invitation instead of queueing it. Err, when set, is returned by every send.
type InviteMailer struct {
	mu   sync.Mutex
	sent []service.InviteEmail
	Err  error
}

// NewInviteMailer creates an empty InviteMailer.
func NewInviteMailer() *InviteMailer {
	return &InviteMailer{}
}

func (m *InviteMailer) SendInviteEmail(_ context.Context, email *service.InviteEmail) error {
	if m.Err != nil {
		return m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, *email)
	return nil
}

// Last returns the newest invitation sent to `to`, if any.
func (m *InviteMailer) Last(to string) (service.InviteEmail, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.sent) - 1; i >= 0; i-- {
		if m.sent[i].To == to {
			return m.sent[i], true
		}
	}
	return service.InviteEmail{}, false
}

// Count returns how many invitations went to `to`.
func (m *InviteMailer) Count(to string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for i := range m.sent {
		if m.sent[i].To == to {
			n++
		}
	}
	return n
}
