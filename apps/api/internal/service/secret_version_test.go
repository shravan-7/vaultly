package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

// threeVersions creates a password secret with values v1, v2, v3.
func threeVersions(t *testing.T, f *secretFixture) service.Secret {
	t.Helper()
	ctx := context.Background()
	sec := f.create(t, &service.SecretInput{Type: "password", Label: "Rotating", Fields: service.SecretFields{"password": "v1"}})
	for _, pw := range []string{"v2", "v3"} {
		_, err := f.svc.Update(ctx, f.ws, f.vault, sec.ID, f.user, &service.SecretUpdate{Fields: service.SecretFields{"password": pw}})
		require.NoError(t, err)
	}
	return sec
}

func TestVersions_ListNewestFirstWithCurrentMarked(t *testing.T) {
	ctx := context.Background()
	f := newSecretFixture(t)
	sec := threeVersions(t, &f)

	versions, err := f.svc.ListVersions(ctx, f.ws, f.vault, sec.ID)
	require.NoError(t, err)
	require.Len(t, versions, 3)
	assert.Equal(t, []int{3, 2, 1}, []int{versions[0].Number, versions[1].Number, versions[2].Number})
	assert.Equal(t, []bool{true, false, false}, []bool{versions[0].IsCurrent, versions[1].IsCurrent, versions[2].IsCurrent})
	for _, v := range versions {
		assert.Empty(t, v.FieldsEnc, "history never carries ciphertext")
		assert.Equal(t, f.user, v.CreatedBy)
	}
}

// An old version can be read without touching the secret.
func TestVersions_ViewOldVersion(t *testing.T) {
	ctx := context.Background()
	f := newSecretFixture(t)
	sec := threeVersions(t, &f)
	versions, err := f.svc.ListVersions(ctx, f.ws, f.vault, sec.ID)
	require.NoError(t, err)
	first := versions[2]

	view, fields, err := f.svc.GetVersion(ctx, f.ws, f.vault, sec.ID, first.ID, f.user, false)
	require.NoError(t, err)
	assert.Nil(t, fields, "no values without reveal")
	assert.Equal(t, 1, view.Number)

	_, fields, err = f.svc.GetVersion(ctx, f.ws, f.vault, sec.ID, first.ID, f.user, true)
	require.NoError(t, err)
	assert.Equal(t, "v1", fields["password"])

	_, current, err := f.svc.Reveal(ctx, f.ws, f.vault, sec.ID, f.user)
	require.NoError(t, err)
	assert.Equal(t, "v3", current["password"], "viewing an old version doesn't change the secret")
}

// Restoring appends a copy as a new version; history is untouched.
func TestVersions_RestoreIsCopyOnWrite(t *testing.T) {
	ctx := context.Background()
	f := newSecretFixture(t)
	sec := threeVersions(t, &f)
	versions, err := f.svc.ListVersions(ctx, f.ws, f.vault, sec.ID)
	require.NoError(t, err)
	before := f.store.Versions(sec.ID)

	got, err := f.svc.RestoreVersion(ctx, f.ws, f.vault, sec.ID, versions[2].ID, f.user)
	require.NoError(t, err)
	assert.Equal(t, 4, got.CurrentVersion)

	_, current, err := f.svc.Reveal(ctx, f.ws, f.vault, sec.ID, f.user)
	require.NoError(t, err)
	assert.Equal(t, "v1", current["password"])

	after := f.store.Versions(sec.ID)
	require.Len(t, after, 4)
	for i := range before {
		assert.Equal(t, before[i], after[i], "existing versions are never modified")
	}
	assert.NotEqual(t, before[0].FieldsEnc, after[3].FieldsEnc, "re-sealed with a fresh nonce, not copied")

	_, err = f.svc.RestoreVersion(ctx, f.ws, f.vault, sec.ID, after[3].ID, f.user)
	require.ErrorIs(t, err, service.ErrVersionAlreadyCurrent)

	require.NoError(t, f.svc.Trash(ctx, f.ws, f.vault, sec.ID, f.user))
	_, err = f.svc.RestoreVersion(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user)
	require.ErrorIs(t, err, service.ErrSecretNotFound, "no restores in the trash")
}

func TestVersions_Labels(t *testing.T) {
	ctx := context.Background()
	f := newSecretFixture(t)
	sec := threeVersions(t, &f)
	versions, err := f.svc.ListVersions(ctx, f.ws, f.vault, sec.ID)
	require.NoError(t, err)

	v, err := f.svc.SetVersionLabel(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user, "  pre-rotation ")
	require.NoError(t, err)
	require.NotNil(t, v.Label)
	assert.Equal(t, "pre-rotation", *v.Label)

	v, err = f.svc.SetVersionLabel(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user, "")
	require.NoError(t, err)
	assert.Nil(t, v.Label, "a blank label clears it")

	_, err = f.svc.SetVersionLabel(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user, strings.Repeat("x", 65))
	require.ErrorIs(t, err, service.ErrInvalidSecret)
	_, err = f.svc.SetVersionLabel(ctx, f.ws, f.vault, sec.ID, uuid.New(), f.user, "x")
	require.ErrorIs(t, err, service.ErrSecretVersionNotFound)
}

// A version is reachable only through its own secret.
func TestVersions_Scoped(t *testing.T) {
	ctx := context.Background()
	f := newSecretFixture(t)
	a := threeVersions(t, &f)
	b := f.create(t, passwordSecret("Other"))
	aVersions, err := f.svc.ListVersions(ctx, f.ws, f.vault, a.ID)
	require.NoError(t, err)

	_, _, err = f.svc.GetVersion(ctx, f.ws, f.vault, b.ID, aVersions[0].ID, f.user, true)
	require.ErrorIs(t, err, service.ErrSecretVersionNotFound)
	_, err = f.svc.RestoreVersion(ctx, f.ws, f.vault, b.ID, aVersions[2].ID, f.user)
	require.ErrorIs(t, err, service.ErrSecretVersionNotFound)
	_, err = f.svc.ListVersions(ctx, uuid.New(), f.vault, a.ID)
	require.ErrorIs(t, err, service.ErrVaultNotFound)
}
