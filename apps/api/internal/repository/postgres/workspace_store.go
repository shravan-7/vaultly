package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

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
		ID:          uuid.UUID(w.ID.Bytes),
		Name:        w.Name,
		Slug:        w.Slug,
		Type:        string(w.Type),
		OwnerID:     uuid.UUID(w.OwnerID.Bytes),
		CreatedAt:   w.CreatedAt.Time,
		UpdatedAt:   w.UpdatedAt.Time,
		IPAllowlist: service.IPAllowlist{People: w.PeopleIpRanges, ServiceAccounts: w.ServiceAccountIpRanges},
	}
	if w.LogoUrl.Valid {
		logo := w.LogoUrl.String
		ws.LogoURL = &logo
	}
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
		out[i] = toWorkspace(&sqlc.Workspace{
			ID: r.ID, Name: r.Name, Slug: r.Slug, Type: r.Type, OwnerID: r.OwnerID,
			LogoUrl: r.LogoUrl, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, DeletedAt: r.DeletedAt,
			PeopleIpRanges: r.PeopleIpRanges, ServiceAccountIpRanges: r.ServiceAccountIpRanges,
		})
		out[i].VaultCount, out[i].SecretCount = int(r.VaultCount), int(r.SecretCount)
		out[i].Role = service.WorkspaceRole(r.MemberRole)
		out[i].MemberCount = int(r.MemberCount)
	}
	return out, nil
}

func (s *workspaceStore) GetForUser(ctx context.Context, id, userID uuid.UUID) (service.Workspace, error) {
	r, err := s.queries(ctx).GetWorkspaceForUser(ctx, sqlc.GetWorkspaceForUserParams{ID: toPgUUID(id), UserID: toPgUUID(userID)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Workspace{}, service.ErrWorkspaceNotFound
		}
		return service.Workspace{}, err
	}
	ws := toWorkspace(&r.Workspace)
	if r.Role.Valid {
		ws.Role = service.WorkspaceRole(r.Role.WorkspaceRole)
	}
	return ws, nil
}

func (s *workspaceStore) GetByID(ctx context.Context, id uuid.UUID) (service.Workspace, error) {
	w, err := s.queries(ctx).GetWorkspaceByID(ctx, toPgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Workspace{}, service.ErrWorkspaceNotFound
		}
		return service.Workspace{}, err
	}
	return toWorkspace(&w), nil
}

func (s *workspaceStore) Lock(ctx context.Context, id uuid.UUID) (service.Workspace, error) {
	w, err := s.queries(ctx).LockWorkspace(ctx, toPgUUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.Workspace{}, service.ErrWorkspaceNotFound
	}
	if err != nil {
		return service.Workspace{}, err
	}
	return toWorkspace(&w), nil
}

func (s *workspaceStore) GetBySlug(ctx context.Context, slug string) (service.Workspace, error) {
	w, err := s.queries(ctx).GetWorkspaceBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.Workspace{}, service.ErrWorkspaceNotFound
	}
	if err != nil {
		return service.Workspace{}, err
	}
	return toWorkspace(&w), nil
}

func (s *workspaceStore) SetIPAllowlist(ctx context.Context, id uuid.UUID, l *service.IPAllowlist) error {
	n, err := s.queries(ctx).SetWorkspaceIPRanges(ctx, sqlc.SetWorkspaceIPRangesParams{
		ID: toPgUUID(id), People: orEmpty(l.People), ServiceAccounts: orEmpty(l.ServiceAccounts),
	})
	if err == nil && n == 0 {
		return service.ErrWorkspaceNotFound
	}
	return err
}

// orEmpty is ranges, or an empty list for nil, which would be NULL.
func orEmpty(ranges []netip.Prefix) []netip.Prefix {
	if ranges == nil {
		return []netip.Prefix{}
	}
	return ranges
}

func (s *workspaceStore) CountContents(ctx context.Context, id, viewerID uuid.UUID) (vaults, secrets int, err error) {
	n, err := s.queries(ctx).CountWorkspaceContents(ctx, sqlc.CountWorkspaceContentsParams{ID: toPgUUID(id), UserID: toPgUUID(viewerID)})
	return int(n.VaultCount), int(n.SecretCount), err
}

func (s *workspaceStore) Rename(ctx context.Context, id, ownerID uuid.UUID, name string) (service.Workspace, error) {
	w, err := s.queries(ctx).RenameWorkspace(ctx, sqlc.RenameWorkspaceParams{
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
	return toWorkspace(&w), nil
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

func (s *workspaceStore) SoftDelete(ctx context.Context, id, ownerID uuid.UUID) (int, error) {
	n, err := s.queries(ctx).SoftDeleteWorkspace(ctx, sqlc.SoftDeleteWorkspaceParams{
		ID:      toPgUUID(id),
		OwnerID: toPgUUID(ownerID),
	})
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, service.ErrWorkspaceNotFound
	}
	return revokeContainerLinks(ctx, s.queries(ctx), id, nil)
}

func (s *workspaceStore) ListDeleted(ctx context.Context, ownerID uuid.UUID, since time.Time) ([]service.Workspace, error) {
	rows, err := s.queries(ctx).ListDeletedWorkspaces(ctx, sqlc.ListDeletedWorkspacesParams{
		OwnerID: toPgUUID(ownerID), Since: pgtype.Timestamptz{Time: since, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.Workspace, len(rows))
	for i := range rows {
		out[i] = toWorkspace(&rows[i])
		out[i].DeletedAt = optTime(rows[i].DeletedAt)
	}
	return out, nil
}

func (s *workspaceStore) Restore(ctx context.Context, id, ownerID uuid.UUID, since time.Time) (service.Workspace, error) {
	w, err := s.queries(ctx).RestoreWorkspace(ctx, sqlc.RestoreWorkspaceParams{
		ID: toPgUUID(id), OwnerID: toPgUUID(ownerID), Since: pgtype.Timestamptz{Time: since, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.Workspace{}, service.ErrWorkspaceNotFound
	}
	if err != nil {
		return service.Workspace{}, workspaceConflict(err)
	}
	if err := s.queries(ctx).EndDeletedUsersAccess(ctx, toPgUUID(id)); err != nil {
		return service.Workspace{}, err
	}
	if _, err := revokeContainerLinks(ctx, s.queries(ctx), id, nil); err != nil {
		return service.Workspace{}, err
	}
	return toWorkspace(&w), nil
}
