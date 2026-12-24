package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type groupStore struct {
	pool *database.Pool
}

// NewGroupStore returns a service.GroupStore backed by postgres.
func NewGroupStore(pool *database.Pool) service.GroupStore {
	return &groupStore{pool: pool}
}

func (s *groupStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toGroup(g *sqlc.Group, err error) (service.Group, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return service.Group{}, service.ErrGroupNotFound
	}
	if err != nil {
		return service.Group{}, err
	}
	return service.Group{ID: uuid.UUID(g.ID.Bytes), Name: g.Name, CreatedAt: g.CreatedAt.Time}, nil
}

func groupNameErr(err error) error {
	if _, dup := uniqueViolation(err); dup {
		return service.ErrGroupNameTaken
	}
	return err
}

func (s *groupStore) Create(ctx context.Context, workspaceID uuid.UUID, name string, createdBy uuid.UUID) (service.Group, error) {
	g, err := s.queries(ctx).CreateGroup(ctx, sqlc.CreateGroupParams{
		WorkspaceID: toPgUUID(workspaceID), Name: name, CreatedBy: toPgUUID(createdBy), MaxGroups: service.GroupLimit,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.Group{}, service.ErrGroupLimit
	}
	return toGroup(&g, groupNameErr(err))
}

func (s *groupStore) List(ctx context.Context, workspaceID uuid.UUID) ([]service.Group, error) {
	rows, err := s.queries(ctx).ListGroups(ctx, toPgUUID(workspaceID))
	if err != nil {
		return nil, err
	}
	out := make([]service.Group, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.Group{
			ID: uuid.UUID(r.ID.Bytes), Name: r.Name, CreatedAt: r.CreatedAt.Time,
			Members: int(r.MemberCount), Vaults: int(r.VaultCount),
		}
	}
	return out, nil
}

func (s *groupStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (service.Group, error) {
	g, err := s.queries(ctx).GetGroup(ctx, sqlc.GetGroupParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	return toGroup(&g, err)
}

func (s *groupStore) Lock(ctx context.Context, workspaceID, id uuid.UUID) (service.Group, error) {
	g, err := s.queries(ctx).LockGroup(ctx, sqlc.LockGroupParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	return toGroup(&g, err)
}

func (s *groupStore) Rename(ctx context.Context, id uuid.UUID, name string) error {
	return groupNameErr(s.queries(ctx).RenameGroup(ctx, sqlc.RenameGroupParams{ID: toPgUUID(id), Name: name}))
}

func (s *groupStore) Delete(ctx context.Context, id uuid.UUID) error {
	q := s.queries(ctx)
	if err := q.ClearGroup(ctx, toPgUUID(id)); err != nil {
		return err
	}
	return q.DeleteGroup(ctx, toPgUUID(id))
}

func (s *groupStore) Members(ctx context.Context, id uuid.UUID) ([]service.GroupMember, error) {
	rows, err := s.queries(ctx).ListGroupMembers(ctx, toPgUUID(id))
	if err != nil {
		return nil, err
	}
	out := make([]service.GroupMember, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.GroupMember{
			UserID: uuid.UUID(r.UserID.Bytes), Email: r.Email, FullName: r.FullName, AvatarURL: optAvatar(r.AvatarUrl),
			Role: service.WorkspaceRole(r.Role), AddedAt: r.CreatedAt.Time,
		}
	}
	return out, nil
}

func (s *groupStore) Vaults(ctx context.Context, id uuid.UUID) ([]service.GroupVault, error) {
	rows, err := s.queries(ctx).ListGroupVaults(ctx, toPgUUID(id))
	if err != nil {
		return nil, err
	}
	out := make([]service.GroupVault, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.GroupVault{ID: uuid.UUID(r.VaultID.Bytes), Name: r.Name, Color: r.Color, AddedAt: r.CreatedAt.Time}
	}
	return out, nil
}

func (s *groupStore) LockMembers(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.queries(ctx).LockGroupMembers(ctx, toPgUUID(id))
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(rows))
	for i := range rows {
		out[i] = uuid.UUID(rows[i].Bytes)
	}
	return out, nil
}

func (s *groupStore) AddMember(ctx context.Context, id, userID, addedBy uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).AddGroupMember(ctx, sqlc.AddGroupMemberParams{
		GroupID: toPgUUID(id), UserID: toPgUUID(userID), AddedBy: toPgUUID(addedBy),
	})
	return n > 0, err
}

func (s *groupStore) RemoveMember(ctx context.Context, id, userID uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).RemoveGroupMember(ctx, sqlc.RemoveGroupMemberParams{GroupID: toPgUUID(id), UserID: toPgUUID(userID)})
	return n > 0, err
}

func (s *groupStore) AddVault(ctx context.Context, id, vaultID, addedBy uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).AddGroupVault(ctx, sqlc.AddGroupVaultParams{
		GroupID: toPgUUID(id), VaultID: toPgUUID(vaultID), AddedBy: toPgUUID(addedBy),
	})
	return n > 0, err
}

func (s *groupStore) RemoveVault(ctx context.Context, id, vaultID uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).RemoveGroupVault(ctx, sqlc.RemoveGroupVaultParams{GroupID: toPgUUID(id), VaultID: toPgUUID(vaultID)})
	return n > 0, err
}

func (s *groupStore) Grant(ctx context.Context, id, grantedBy uuid.UUID, of service.GroupGrants) error {
	_, err := s.queries(ctx).CreateGroupGrants(ctx, sqlc.CreateGroupGrantsParams{
		GroupID: toPgUUID(id), GrantedBy: toPgUUID(grantedBy), UserID: optUUID(of.UserID), VaultID: optUUID(of.VaultID),
	})
	return err
}

func (s *groupStore) Revoke(ctx context.Context, id uuid.UUID, of service.GroupGrants) error {
	_, err := s.queries(ctx).RevokeGroupGrants(ctx, sqlc.RevokeGroupGrantsParams{
		GroupID: toPgUUID(id), UserID: optUUID(of.UserID), VaultID: optUUID(of.VaultID),
	})
	return err
}
