package mock

import (
	"context"

	"github.com/shravan-7/vaultly/internal/service"
)

// VaultAccessMailer is an in-memory service.VaultAccessMailer that records every
// email instead of queueing it. To returns the ones sent to an address.
type VaultAccessMailer struct {
	mailRecorder[service.VaultAccessEmail]
}

// NewVaultAccessMailer creates an empty VaultAccessMailer.
func NewVaultAccessMailer() *VaultAccessMailer {
	return &VaultAccessMailer{mailRecorder[service.VaultAccessEmail]{to: func(e *service.VaultAccessEmail) string { return e.To }}}
}

func (m *VaultAccessMailer) SendVaultAccessEmail(_ context.Context, e *service.VaultAccessEmail) error {
	m.record(e)
	return nil
}
