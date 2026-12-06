package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func TestEffectiveStatus(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Second), now.Add(time.Hour)
	cases := []struct {
		status service.SecretStatus
		at     *time.Time
		want   service.SecretStatus
	}{
		{"active", nil, "active"},
		{"active", &future, "active"},
		{"active", &past, "expired"},
		{"active", &now, "expired"},
		{"expired", &future, "expired"},
		{"trashed", &past, "trashed"},
	}
	for _, tc := range cases {
		assert.Equalf(t, tc.want, service.EffectiveStatus(tc.status, tc.at, now), "%s/%v", tc.status, tc.at)
	}
}

// Reads show expiry immediately; the job persists it; the secret stays
// readable; a new date re-opens it.
func TestSecretExpiry(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	in := passwordSecret("Expiring")
	future := time.Now().Add(time.Hour)
	in.ExpiresAt = &future
	sec := f.create(t, in)
	keep := f.create(t, passwordSecret("Keep"))

	f.store.SetExpiresAt(sec.ID, time.Now().Add(-time.Minute))
	got, err := f.svc.Get(ctx, f.ref(sec.ID))
	require.NoError(t, err)
	assert.Equal(t, service.SecretStatusExpired, got.Status)
	assert.Equal(t, service.SecretStatusActive, f.store.StoredStatus(sec.ID))

	page, err := f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{Status: service.SecretStatusExpired}, 20, 0)
	require.NoError(t, err)
	require.Len(t, page.Secrets, 1)
	assert.Equal(t, sec.ID, page.Secrets[0].ID)

	expiry := service.NewSecretExpiryService(f.store, mock.NewTransactor(), f.audit, zap.NewNop())
	require.NoError(t, expiry.ExpireDueSecrets(ctx))
	assert.Equal(t, service.SecretStatusExpired, f.store.StoredStatus(sec.ID))
	assert.Equal(t, service.SecretStatusActive, f.store.StoredStatus(keep.ID))
	entries := f.audit.Entries()
	last := entries[len(entries)-1]
	assert.Equal(t, service.AuditSecretExpired, last.Action, "the job records a system event")
	assert.Nil(t, last.ActorID)
	assert.Equal(t, sec.ID, *last.ResourceID)
	require.NoError(t, expiry.ExpireDueSecrets(ctx), "idempotent")
	assert.Len(t, f.audit.Entries(), len(entries), "nothing new to record")

	_, fields, err := f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
	require.NoError(t, err)
	assert.NotEmpty(t, fields["password"], "expired secrets stay readable")

	later := time.Now().Add(24 * time.Hour)
	got, err = f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{SetExpiresAt: true, ExpiresAt: &later})
	require.NoError(t, err)
	assert.Equal(t, service.SecretStatusActive, got.Status, "a new date re-opens it")
}
