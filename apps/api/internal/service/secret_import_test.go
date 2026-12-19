package service_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

// Slice 9.1: rows are checked as Create checks them; the good ones are
// created together, audited once.

func importRows() []service.ImportRow {
	return []service.ImportRow{
		{Row: 2, Input: service.SecretInput{
			Type: service.SecretTypePassword, Label: "Admin", Tags: []string{"work"},
			Fields:       service.SecretFields{"username": "admin", "password": "pw", "url": ""},
			CustomFields: []service.CustomField{{Name: " PIN ", Value: "1", Hidden: true}},
		}},
		{Row: 3, Input: service.SecretInput{Type: service.SecretTypePassword, Label: "No password", Fields: service.SecretFields{"username": "u"}}},
		{Row: 5, Input: service.SecretInput{Type: service.SecretTypeSecureNote, Label: "Safe", Fields: service.SecretFields{"content": "12-34"}}},
	}
}

func TestImport_PreviewWritesNothing(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	plan, err := f.svc.PreviewImport(ctx, f.ws, f.vault, f.user, importRows(),
		[]service.ImportProblem{{Row: 4, Label: "Card", Reason: "cards have no type"}})
	require.NoError(t, err)

	require.Len(t, plan.Planned, 2)
	assert.Equal(t, service.ImportPlanned{
		Row: 2, Label: "Admin", Type: service.SecretTypePassword, Tags: []string{"work"},
		Fields: []string{"username", "password"}, CustomFields: []string{"PIN"},
	}, plan.Planned[0], "names, never values")
	assert.Equal(t, []service.ImportProblem{
		{Row: 3, Label: "No password", Reason: "fields.password: is required"},
		{Row: 4, Label: "Card", Reason: "cards have no type"},
	}, plan.Problems, "in file order")

	page, err := f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{}, 50, 0)
	require.NoError(t, err)
	assert.Empty(t, page.Secrets)
	assert.Empty(t, f.audit.Actions()[1:], "only the vault's creation")
}

func TestImport_CreatesTheGoodRowsAuditedOnce(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	before := len(f.audit.Actions())
	plan, err := f.svc.Import(ctx, f.ws, f.vault, f.user, "Production", "bitwarden", importRows(), nil)
	require.NoError(t, err)
	assert.Len(t, plan.Planned, 2)
	assert.Len(t, plan.Problems, 1)

	page, err := f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{}, 50, 0)
	require.NoError(t, err)
	require.Len(t, page.Secrets, 2)
	for _, s := range page.Secrets {
		assert.Equal(t, 1, s.CurrentVersion)
		if s.Label == "Admin" {
			_, fields, err := f.svc.Reveal(ctx, f.ref(s.ID), f.user)
			require.NoError(t, err)
			_, custom, err := service.SplitSecretFields(fields)
			require.NoError(t, err)
			assert.Equal(t, "pw", fields["password"])
			assert.Equal(t, []service.CustomField{{Name: "PIN", Value: "1", Hidden: true}}, custom)
		}
	}

	entries := f.audit.Entries()
	imported := entries[before]
	assert.Equal(t, service.AuditVaultImported, imported.Action)
	assert.Equal(t, "Production", imported.ResourceLabel)
	assert.JSONEq(t, `{"format": "bitwarden", "created": 2, "skipped": 1}`, string(imported.Metadata))
	assert.NotContains(t, f.audit.Actions()[before:], service.AuditSecretCreated, "one event, not one per secret")
}

func TestImport_RefusesNothingToDoTooMuchAndViewers(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())

	bad := importRows()[1:2]
	_, err := f.svc.Import(ctx, f.ws, f.vault, f.user, "Production", "csv", bad, nil)
	require.ErrorIs(t, err, service.ErrImportEmpty)

	many := make([]service.ImportRow, service.MaxImportRows+1)
	_, err = f.svc.PreviewImport(ctx, f.ws, f.vault, f.user, many, nil)
	var verr *service.SecretValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "content", verr.Field)

	viewer := asRole(t.Context(), service.RoleViewer, uuid.New())
	_, err = f.svc.PreviewImport(viewer, f.ws, f.vault, f.user, importRows(), nil)
	require.ErrorIs(t, err, service.ErrForbidden)
}
