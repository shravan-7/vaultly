package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// Unique indexes whose violations map to domain conflicts.
const (
	workspaceSlugUniqueIdx      = "workspaces_slug_unique_idx"
	workspaceOwnerNameUniqueIdx = "workspaces_owner_name_unique_idx"
)

type workspaceStore struct {
	pool *database.Pool
}

// NewWorkspaceStore returns a service.WorkspaceStore backed by postgres/sqlc.
func NewWorkspaceStore(pool *database.Pool) service.WorkspaceStore {
	return &workspaceStore{pool: pool}
}

func (s *workspaceStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toWorkspace(w *sqlc.Workspace) service.Workspace {
	ws := service.Workspace{
		ID:        uuid.UUID(w.ID.Bytes),
		Name:      w.Name,
		Slug:      w.Slug,
		Type:      string(w.Type),
		Plan:      string(w.Plan),
		OwnerID:   uuid.UUID(w.OwnerID.Bytes),
		CreatedAt: w.CreatedAt.Time,
		UpdatedAt: w.UpdatedAt.Time,
	}
	if w.LogoUrl.Valid {
		logo := w.LogoUrl.String
		ws.LogoURL = &logo
	}
	return ws
}

// toCountedWorkspace maps a workspace row that carries live contents counts.
func toCountedWorkspace(row *sqlc.GetWorkspaceByIDRow) service.Workspace {
	ws := toWorkspace(&sqlc.Workspace{
		ID: row.ID, Name: row.Name, Slug: row.Slug, Type: row.Type, Plan: row.Plan,
		OwnerID: row.OwnerID, LogoUrl: row.LogoUrl, CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt, DeletedAt: row.DeletedAt,
	})
	ws.VaultCount = int(row.VaultCount)
	ws.SecretCount = int(row.SecretCount)
	return ws
}

// uniqueViolation reports the constraint a unique-violation error names, if
// err is one.
func uniqueViolation(err error) (string, bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName, true
	}
	return "", false
}

// workspaceConflict maps a unique violation on workspaces to its domain error.
func workspaceConflict(err error) error {
	switch idx, _ := uniqueViolation(err); idx {
	case workspaceSlugUniqueIdx:
		return service.ErrWorkspaceSlugTaken
	case workspaceOwnerNameUniqueIdx:
		return service.ErrWorkspaceNameTaken
	default:
		return err
	}
}

func (s *workspaceStore) Create(ctx context.Context, ownerID uuid.UUID, name, slug string) (service.Workspace, error) {
	w, err := s.queries(ctx).CreateWorkspace(ctx, sqlc.CreateWorkspaceParams{
		Name:    name,
		Slug:    slug,
		OwnerID: toPgUUID(ownerID),
	})
	if err != nil {
		return service.Workspace{}, workspaceConflict(err)
	}
	return toWorkspace(&w), nil
}

func (s *workspaceStore) ListForMember(ctx context.Context, userID uuid.UUID) ([]service.Workspace, error) {
	rows, err := s.queries(ctx).ListWorkspacesForMember(ctx, toPgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]service.Workspace, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = toCountedWorkspace(&sqlc.GetWorkspaceByIDRow{
			ID: r.ID, Name: r.Name, Slug: r.Slug, Type: r.Type, Plan: r.Plan, OwnerID: r.OwnerID,
			LogoUrl: r.LogoUrl, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, DeletedAt: r.DeletedAt,
			VaultCount: r.VaultCount, SecretCount: r.SecretCount,
		})
		out[i].Role = service.WorkspaceRole(r.MemberRole)
	}
	return out, nil
}

func (s *workspaceStore) GetByID(ctx context.Context, id, viewerID uuid.UUID) (service.Workspace, error) {
	w, err := s.queries(ctx).GetWorkspaceByID(ctx, sqlc.GetWorkspaceByIDParams{ID: toPgUUID(id), UserID: toPgUUID(viewerID)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Workspace{}, service.ErrWorkspaceNotFound
		}
		return service.Workspace{}, err
	}
	return toCountedWorkspace(&w), nil
}

func (s *workspaceStore) Rename(ctx context.Context, id, ownerID uuid.UUID, name string) (service.Workspace, error) {
	_, err := s.queries(ctx).RenameWorkspace(ctx, sqlc.RenameWorkspaceParams{
		Name:    name,
		ID:      toPgUUID(id),
		OwnerID: toPgUUID(ownerID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Workspace{}, service.ErrWorkspaceNotFound
		}
		return service.Workspace{}, workspaceConflict(err)
	}
	// Re-read so the response carries the live counts like every other read.
	return s.GetByID(ctx, id, ownerID)
}

func (s *workspaceStore) SetOwner(ctx context.Context, id, ownerID, newOwnerID uuid.UUID) error {
	n, err := s.queries(ctx).SetWorkspaceOwner(ctx, sqlc.SetWorkspaceOwnerParams{
		ID: toPgUUID(id), OwnerID: toPgUUID(ownerID), NewOwnerID: toPgUUID(newOwnerID),
	})
	if err != nil {
		return workspaceConflict(err)
	}
	if n == 0 {
		return service.ErrWorkspaceNotFound
	}
	return nil
}

func (s *workspaceStore) SoftDelete(ctx context.Context, id, ownerID uuid.UUID) error {
	n, err := s.queries(ctx).SoftDeleteWorkspace(ctx, sqlc.SoftDeleteWorkspaceParams{
		ID:      toPgUUID(id),
		OwnerID: toPgUUID(ownerID),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrWorkspaceNotFound
	}
	return nil
}
