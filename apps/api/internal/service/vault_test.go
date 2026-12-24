package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func strPtr(s string) *string { return &s }

func TestVaultCreate_NormalizesAndDefaults(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	ws, user := uuid.New(), uuid.New()

	v, err := svc.Create(ctx, ws, user, service.VaultInput{Name: "  Production ", Description: " creds  "})
	require.NoError(t, err)
	assert.Equal(t, "Production", v.Name)
	assert.Equal(t, "creds", v.Description)
	assert.Equal(t, service.DefaultVaultColor, v.Color)
	assert.Equal(t, ws, v.WorkspaceID)
	assert.Equal(t, user, v.CreatedBy)

	v, err = svc.Create(ctx, ws, user, service.VaultInput{Name: "Staging", Color: "#EF4444"})
	require.NoError(t, err)
	assert.Equal(t, "#ef4444", v.Color, "colors are stored lowercase")
}

func TestVaultCreate_Validation(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	ws, user := uuid.New(), uuid.New()

	for _, bad := range []string{"", "  ", strings.Repeat("v", 65), "two\nlines"} {
		_, err := svc.Create(ctx, ws, user, service.VaultInput{Name: bad})
		require.ErrorIsf(t, err, service.ErrInvalidVaultName, "name %q", bad)
	}
	_, err := svc.Create(ctx, ws, user, service.VaultInput{Name: "ok", Description: strings.Repeat("d", 501)})
	require.ErrorIs(t, err, service.ErrInvalidVaultDescription)
	for _, bad := range []string{"red", "#fff", "#12345g", "6366f1"} {
		_, err = svc.Create(ctx, ws, user, service.VaultInput{Name: "ok " + bad, Color: bad})
		require.ErrorIsf(t, err, service.ErrInvalidVaultColor, "color %q", bad)
	}
}

// Names are unique within a workspace, never across workspaces.
func TestVaultNames_UniquePerWorkspace(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	wsA, wsB, user := uuid.New(), uuid.New(), uuid.New()

	_, err := svc.Create(ctx, wsA, user, service.VaultInput{Name: "Production"})
	require.NoError(t, err)
	_, err = svc.Create(ctx, wsA, user, service.VaultInput{Name: "production"})
	require.ErrorIs(t, err, service.ErrVaultNameTaken)
	_, err = svc.Create(ctx, wsB, user, service.VaultInput{Name: "Production"})
	require.NoError(t, err, "another workspace may reuse the name")
}

// A vault is invisible from any other workspace: every operation is "not
// found" there, never "forbidden", so ids don't leak across tenants.
func TestVault_NoCrossWorkspaceAccess(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	wsA, wsB, user := uuid.New(), uuid.New(), uuid.New()
	v, err := svc.Create(ctx, wsA, user, service.VaultInput{Name: "Production"})
	require.NoError(t, err)

	_, err = svc.Get(ctx, wsB, v.ID)
	require.ErrorIs(t, err, service.ErrVaultNotFound)
	_, err = svc.Update(ctx, wsB, v.ID, uuid.New(), service.VaultPatch{Name: strPtr("Mine")})
	require.ErrorIs(t, err, service.ErrVaultNotFound)
	require.ErrorIs(t, svc.Delete(ctx, wsB, v.ID, uuid.New()), service.ErrVaultNotFound)
	page, err := svc.List(ctx, wsB, "", "", 20, 0)
	require.NoError(t, err)
	assert.Empty(t, page.Vaults)

	got, err := svc.Get(ctx, wsA, v.ID)
	require.NoError(t, err)
	assert.Equal(t, "Production", got.Name, "untouched in its own workspace")
}

func TestVaultUpdate_Partial(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	ws, user := uuid.New(), uuid.New()
	v, err := svc.Create(ctx, ws, user, service.VaultInput{Name: "Production", Description: "prod", Color: "#ef4444"})
	require.NoError(t, err)
	_, err = svc.Create(ctx, ws, user, service.VaultInput{Name: "Staging"})
	require.NoError(t, err)

	got, err := svc.Update(ctx, ws, v.ID, uuid.New(), service.VaultPatch{Description: strPtr("all prod creds")})
	require.NoError(t, err)
	assert.Equal(t, "Production", got.Name, "unset fields are kept")
	assert.Equal(t, "#ef4444", got.Color)
	assert.Equal(t, "all prod creds", got.Description)

	got, err = svc.Update(ctx, ws, v.ID, uuid.New(), service.VaultPatch{Name: strPtr(" Prod "), Color: strPtr("#22C55E")})
	require.NoError(t, err)
	assert.Equal(t, "Prod", got.Name)
	assert.Equal(t, "#22c55e", got.Color)

	_, err = svc.Update(ctx, ws, v.ID, uuid.New(), service.VaultPatch{Name: strPtr("staging")})
	require.ErrorIs(t, err, service.ErrVaultNameTaken)
	_, err = svc.Update(ctx, ws, v.ID, uuid.New(), service.VaultPatch{Color: strPtr("blue")})
	require.ErrorIs(t, err, service.ErrInvalidVaultColor)
}

func TestVaultList_SearchAndPaging(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	ws, user := uuid.New(), uuid.New()
	for _, name := range []string{"Charlie", "alpha", "Bravo"} {
		_, err := svc.Create(ctx, ws, user, service.VaultInput{Name: name, Description: "team " + strings.ToLower(name)})
		require.NoError(t, err)
	}

	page, err := svc.List(ctx, ws, "", "", 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total)
	require.Len(t, page.Vaults, 2)
	assert.Equal(t, []string{"alpha", "Bravo"}, []string{page.Vaults[0].Name, page.Vaults[1].Name}, "case-insensitive name order")

	page, err = svc.List(ctx, ws, "", "", 2, 2)
	require.NoError(t, err)
	require.Len(t, page.Vaults, 1)
	assert.Equal(t, "Charlie", page.Vaults[0].Name)

	page, err = svc.List(ctx, ws, "  BRAV ", "", 20, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, page.Total, "search is trimmed and case-insensitive")
}

func TestVaultDelete(t *testing.T) {
	ctx := asOwner(context.Background())
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	ws, user := uuid.New(), uuid.New()
	v, err := svc.Create(ctx, ws, user, service.VaultInput{Name: "Production"})
	require.NoError(t, err)

	require.NoError(t, svc.Delete(ctx, ws, v.ID, uuid.New()))
	_, err = svc.Get(ctx, ws, v.ID)
	require.ErrorIs(t, err, service.ErrVaultNotFound)
	require.ErrorIs(t, svc.Delete(ctx, ws, v.ID, uuid.New()), service.ErrVaultNotFound, "deleting twice is not found")

	_, err = svc.Create(ctx, ws, user, service.VaultInput{Name: "Production"})
	require.NoError(t, err, "deleting frees the name")
}
