package mock

import (
	"context"
	"sync"
	"time"

	"github.com/shravan-7/vaultly/internal/service"
)

// AccountMailer is an in-memory service.AccountMailer that records every
// email instead of queueing it. Err, when set, is returned by every send.
type AccountMailer struct {
	mu   sync.Mutex
	sent []service.AccountEmail
	Err  error
}

// NewAccountMailer creates an empty AccountMailer.
func NewAccountMailer() *AccountMailer {
	return &AccountMailer{}
}

func (m *AccountMailer) SendAccountEmail(_ context.Context, email *service.AccountEmail) error {
	if m.Err != nil {
		return m.Err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, *email)
	return nil
}

// Sent returns a copy of every recorded email, oldest first.
func (m *AccountMailer) Sent() []service.AccountEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]service.AccountEmail(nil), m.sent...)
}

// Last returns the newest email of kind sent to `to`, if any.
func (m *AccountMailer) Last(kind service.AccountEmailKind, to string) (service.AccountEmail, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.sent) - 1; i >= 0; i-- {
		if m.sent[i].Kind == kind && m.sent[i].To == to {
			return m.sent[i], true
		}
	}
	return service.AccountEmail{}, false
}

// EmailCooldown is an in-memory service.EmailCooldown. Running cooldowns
// never expire on their own; Clear ends them. Err, when set, is returned by
// every Start.
type EmailCooldown struct {
	mu      sync.Mutex
	running map[string]bool
	Err     error
}

// NewEmailCooldown creates an EmailCooldown with nothing running.
func NewEmailCooldown() *EmailCooldown {
	return &EmailCooldown{running: map[string]bool{}}
}

func (c *EmailCooldown) Start(_ context.Context, key string, d time.Duration) (started bool, retryAfter time.Duration, err error) {
	if c.Err != nil {
		return false, 0, c.Err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running[key] {
		return false, d, nil
	}
	c.running[key] = true
	return true, 0, nil
}

func (c *EmailCooldown) Release(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.running, key)
	return nil
}

// Clear ends every running cooldown.
func (c *EmailCooldown) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running = map[string]bool{}
}
