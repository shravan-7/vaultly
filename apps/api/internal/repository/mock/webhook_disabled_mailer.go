package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// WebhookDisabledMailer is an in-memory service.WebhookDisabledMailer that
// records every email. To returns the ones sent to an address.
type WebhookDisabledMailer struct {
	mailRecorder[service.WebhookDisabledEmail]
}

// NewWebhookDisabledMailer creates an empty WebhookDisabledMailer.
func NewWebhookDisabledMailer() *WebhookDisabledMailer {
	return &WebhookDisabledMailer{mailRecorder[service.WebhookDisabledEmail]{to: func(e *service.WebhookDisabledEmail) string { return e.To }}}
}

// SendWebhookDisabledEmail records e.
func (m *WebhookDisabledMailer) SendWebhookDisabledEmail(_ context.Context, e *service.WebhookDisabledEmail) error {
	m.record(e)
	return nil
}
