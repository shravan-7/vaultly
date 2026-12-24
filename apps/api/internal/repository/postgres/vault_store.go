package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

const vaultNameUniqueIdx = "vaults_name_workspace_unique_idx"

type vaultStore struct {
	pool *database.Pool
}

// NewVaultStore returns a service.VaultStore backed by postgres/sqlc.
func NewVaultStore(pool *database.Pool) service.VaultStore {
	return &vaultStore{pool: pool}
}

func (s *vaultStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toVault(v *sqlc.Vault) service.Vault {
	return service.Vault{
		ID:          uuid.UUID(v.ID.Bytes),
		WorkspaceID: uuid.UUID(v.WorkspaceID.Bytes),
		Name:        v.Name,
		Description: v.Description,
		Color:       v.Color,
		CreatedBy:   uuid.UUID(v.CreatedBy.Bytes),
		CreatedAt:   v.CreatedAt.Time,
		UpdatedAt:   v.UpdatedAt.Time,
	}
}

func vaultConflict(err error) error {
	if idx, ok := uniqueViolation(err); ok && idx == vaultNameUniqueIdx {
		return service.ErrVaultNameTaken
	}
	return err
}

// escapeLike makes a user's search text match literally inside ILIKE.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (s *vaultStore) Create(ctx context.Context, workspaceID, createdBy uuid.UUID, name, description, color string) (service.Vault, error) {
	v, err := s.queries(ctx).CreateVault(ctx, sqlc.CreateVaultParams{
		WorkspaceID: toPgUUID(workspaceID),
		Name:        name,
		Description: description,
		Color:       color,
		CreatedBy:   toPgUUID(createdBy),
	})
	if err != nil {
		return service.Vault{}, vaultConflict(err)
	}
	return toVault(&v), nil
}

func (s *vaultStore) List(ctx context.Context, workspaceID, userID uuid.UUID, search string, sort service.VaultSort, limit, offset int) (service.VaultPage, error) {
	q := s.queries(ctx)
	search = escapeLike(search)
	rows, err := q.ListVaultsByWorkspace(ctx, sqlc.ListVaultsByWorkspaceParams{
		WorkspaceID: toPgUUID(workspaceID),
		UserID:      toPgUUID(userID),
		Search:      search,
		Sort:        string(sort),
		PageLimit:   int32(limit),  //nolint:gosec // bounded by pagination.MaxPerPage
		PageOffset:  int32(offset), //nolint:gosec // page and perPage are both clamped (pagination.MaxPage)
	})
	if err != nil {
		return service.VaultPage{}, err
	}
	page := service.VaultPage{Vaults: make([]service.Vault, len(rows))}
	for i := range rows {
		r := &rows[i]
		page.Vaults[i] = toVault(&sqlc.Vault{
			ID: r.ID, WorkspaceID: r.WorkspaceID, Name: r.Name, Description: r.Description,
			Color: r.Color, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
		page.Vaults[i].SecretCount = int(r.SecretCount)
		page.Vaults[i].CanOpen = r.CanOpen
		page.Vaults[i].AccessExpiresAt = optTime(r.AccessExpiresAt)
		page.Vaults[i].Pinned = r.Pinned
		people := int(r.PeopleCount)
		page.Vaults[i].Use = &service.VaultUse{
			People: &people, Expiring: int(r.ExpiringCount), ChangedAt: optTime(r.ChangedAt),
		}
		page.Total = int(r.TotalCount)
	}
	if len(rows) == 0 && offset > 0 {
		total, err := q.CountVaultsByWorkspace(ctx, sqlc.CountVaultsByWorkspaceParams{
			WorkspaceID: toPgUUID(workspaceID),
			Search:      search,
		})
		if err != nil {
			return service.VaultPage{}, err
		}
		page.Total = int(total)
	}
	return page, nil
}

func (s *vaultStore) Pin(ctx context.Context, workspaceID, userID, id uuid.UUID) error {
	r, err := s.queries(ctx).AddVaultPin(ctx, sqlc.AddVaultPinParams{
		VaultID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
		MaxPins: service.VaultPinLimit,
	})
	switch {
	case err != nil:
		return err
	case !r.Found:
		return service.ErrVaultNotFound
	case !r.Kept:
		return service.ErrVaultPinLimit
	}
	return nil
}

func (s *vaultStore) Unpin(ctx context.Context, workspaceID, userID, id uuid.UUID) error {
	return s.queries(ctx).RemoveVaultPin(ctx, sqlc.RemoveVaultPinParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID), VaultID: toPgUUID(id),
	})
}

func (s *vaultStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (service.Vault, error) {
	return s.GetAs(ctx, workspaceID, id, uuid.Nil)
}

func (s *vaultStore) GetAs(ctx context.Context, workspaceID, id, userID uuid.UUID) (service.Vault, error) {
	v, err := s.queries(ctx).GetVaultByID(ctx, sqlc.GetVaultByIDParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Vault{}, service.ErrVaultNotFound
		}
		return service.Vault{}, err
	}
	vault := toVault(&sqlc.Vault{
		ID: v.ID, WorkspaceID: v.WorkspaceID, Name: v.Name, Description: v.Description,
		Color: v.Color, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	})
	vault.SecretCount = int(v.SecretCount)
	vault.CanOpen = v.CanOpen
	vault.AccessExpiresAt = optTime(v.AccessExpiresAt)
	return vault, nil
}

// CanOpen asks the database's can_open_vault(), the one access predicate
// (ADR-044).
func (s *vaultStore) CanOpen(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) (bool, error) {
	ok, err := s.queries(ctx).GetVaultAccess(ctx, sqlc.GetVaultAccessParams{
		VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, service.ErrVaultNotFound
	}
	return ok, err
}

func optText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (s *vaultStore) Update(ctx context.Context, workspaceID, id uuid.UUID, patch service.VaultPatch) (service.Vault, error) {
	_, err := s.queries(ctx).UpdateVault(ctx, sqlc.UpdateVaultParams{
		Name:        optText(patch.Name),
		Description: optText(patch.Description),
		Color:       optText(patch.Color),
		ID:          toPgUUID(id),
		WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Vault{}, service.ErrVaultNotFound
		}
		return service.Vault{}, vaultConflict(err)
	}
	// Re-read so the response carries the live secret count.
	return s.Get(ctx, workspaceID, id)
}

func (s *vaultStore) SoftDelete(ctx context.Context, workspaceID, id uuid.UUID) (int, error) {
	n, err := s.queries(ctx).SoftDeleteVault(ctx, sqlc.SoftDeleteVaultParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, service.ErrVaultNotFound
	}
	return revokeContainerLinks(ctx, s.queries(ctx), workspaceID, &id)
}

func (s *vaultStore) ListDeleted(ctx context.Context, workspaceID uuid.UUID, limit, offset int) (service.VaultPage, error) {
	rows, err := s.queries(ctx).ListDeletedVaults(ctx, sqlc.ListDeletedVaultsParams{
		WorkspaceID: toPgUUID(workspaceID), PageLimit: clampInt32(limit), PageOffset: clampInt32(offset),
	})
	if err != nil {
		return service.VaultPage{}, err
	}
	page := service.VaultPage{Vaults: make([]service.Vault, len(rows))}
	for i := range rows {
		r := &rows[i]
		page.Vaults[i] = toVault(&sqlc.Vault{
			ID: r.ID, WorkspaceID: r.WorkspaceID, Name: r.Name, Description: r.Description,
			Color: r.Color, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
		page.Vaults[i].SecretCount = int(r.SecretCount)
		page.Vaults[i].DeletedAt = optTime(r.DeletedAt)
		page.Total = int(r.TotalCount)
	}
	return page, nil
}

func (s *vaultStore) Restore(ctx context.Context, workspaceID, id uuid.UUID) (int, error) {
	n, err := s.queries(ctx).RestoreVault(ctx, sqlc.RestoreVaultParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if err != nil {
		return 0, vaultConflict(err)
	}
	if n == 0 {
		return 0, service.ErrVaultNotFound
	}
	return revokeContainerLinks(ctx, s.queries(ctx), workspaceID, &id)
}

// revokeContainerLinks revokes every share link into a vault, or (vaultID nil)
// into a workspace, and returns how many.
func revokeContainerLinks(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID, vaultID *uuid.UUID) (int, error) {
	params := sqlc.RevokeContainerShareLinksParams{WorkspaceID: toPgUUID(workspaceID)}
	if vaultID != nil {
		params.VaultID = toPgUUID(*vaultID)
	}
	n, err := q.RevokeContainerShareLinks(ctx, params)
	return int(n), err
}
