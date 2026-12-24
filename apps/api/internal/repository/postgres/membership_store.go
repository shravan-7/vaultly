package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// membershipLiveIdx keeps one live membership per person per workspace.
const membershipLiveIdx = "workspace_memberships_live_idx"

type membershipStore struct {
	pool *database.Pool
}

// NewMembershipStore returns a service.MembershipStore backed by postgres/sqlc.
func NewMembershipStore(pool *database.Pool) service.MembershipStore {
	return &membershipStore{pool: pool}
}

func (s *membershipStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toMembership(m *sqlc.WorkspaceMembership) service.Membership {
	out := service.Membership{
		ID:          uuid.UUID(m.ID.Bytes),
		WorkspaceID: uuid.UUID(m.WorkspaceID.Bytes),
		UserID:      uuid.UUID(m.UserID.Bytes),
		Role:        service.WorkspaceRole(m.Role),
		JoinedAt:    m.JoinedAt.Time,
	}
	if m.InvitedBy.Valid {
		by := uuid.UUID(m.InvitedBy.Bytes)
		out.InvitedBy = &by
	}
	return out
}

func nullWorkspaceRole(r service.WorkspaceRole) sqlc.NullWorkspaceRole {
	return sqlc.NullWorkspaceRole{WorkspaceRole: sqlc.WorkspaceRole(r), Valid: r != ""}
}

func (s *membershipStore) Add(ctx context.Context, workspaceID, userID uuid.UUID, role service.WorkspaceRole, invitedBy *uuid.UUID) (service.Membership, error) {
	var by pgtype.UUID
	if invitedBy != nil {
		by = toPgUUID(*invitedBy)
	}
	m, err := s.queries(ctx).AddWorkspaceMembership(ctx, sqlc.AddWorkspaceMembershipParams{
		WorkspaceID: toPgUUID(workspaceID),
		UserID:      toPgUUID(userID),
		Role:        sqlc.WorkspaceRole(role),
		InvitedBy:   by,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The workspace was deleted (Slice 7.2: its owner's account went).
		return service.Membership{}, service.ErrWorkspaceNotFound
	}
	if err != nil {
		// A concurrent add of the same person won the live-membership index.
		if idx, ok := uniqueViolation(err); ok && idx == membershipLiveIdx {
			return service.Membership{}, service.ErrAlreadyMember
		}
		return service.Membership{}, err
	}
	return toMembership(&m), nil
}

func (s *membershipStore) GetLive(ctx context.Context, workspaceID, userID uuid.UUID) (service.Membership, error) {
	m, err := s.queries(ctx).GetLiveWorkspaceMembership(ctx, sqlc.GetLiveWorkspaceMembershipParams{
		WorkspaceID: toPgUUID(workspaceID),
		UserID:      toPgUUID(userID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Membership{}, service.ErrMembershipNotFound
		}
		return service.Membership{}, err
	}
	return toMembership(&m), nil
}

func (s *membershipStore) ListMembers(ctx context.Context, workspaceID uuid.UUID, role service.WorkspaceRole, limit, offset int) (service.MemberPage, error) {
	q := s.queries(ctx)
	rows, err := q.ListWorkspaceMembers(ctx, sqlc.ListWorkspaceMembersParams{
		WorkspaceID: toPgUUID(workspaceID),
		Role:        nullWorkspaceRole(role),
		PageLimit:   int32(limit),  //nolint:gosec // bounded by pagination.MaxPerPage
		PageOffset:  int32(offset), //nolint:gosec // page and perPage are both clamped (pagination.MaxPage)
	})
	if err != nil {
		return service.MemberPage{}, err
	}
	total, err := q.CountWorkspaceMembers(ctx, sqlc.CountWorkspaceMembersParams{
		WorkspaceID: toPgUUID(workspaceID),
		Role:        nullWorkspaceRole(role),
	})
	if err != nil {
		return service.MemberPage{}, err
	}
	members := make([]service.Member, len(rows))
	for i := range rows {
		members[i] = toMember((*sqlc.LockLiveWorkspaceMemberRow)(&rows[i]))
	}
	return service.MemberPage{Members: members, Total: int(total)}, nil
}

func (s *membershipStore) Describe(ctx context.Context, workspaceID uuid.UUID, members []service.Member) error {
	at := make(map[uuid.UUID]*service.Member, len(members))
	ids := make([]uuid.UUID, len(members))
	for i := range members {
		ids[i], at[members[i].UserID] = members[i].UserID, &members[i]
	}
	rows, err := s.queries(ctx).DescribeWorkspaceMembers(ctx, sqlc.DescribeWorkspaceMembersParams{
		WorkspaceID: toPgUUID(workspaceID), UserIds: toPgUUIDs(ids),
	})
	if err != nil {
		return err
	}
	for i := range rows {
		if m := at[uuid.UUID(rows[i].UserID.Bytes)]; m != nil {
			m.LastActiveAt, m.Groups = optTime(rows[i].LastActiveAt), rows[i].GroupNames
		}
	}
	return nil
}

// toMember maps a membership joined with its user (ListWorkspaceMembers and
// LockLiveWorkspaceMember select the same columns).
func toMember(r *sqlc.LockLiveWorkspaceMemberRow) service.Member {
	m := service.Member{
		UserID:   uuid.UUID(r.UserID.Bytes),
		Email:    r.Email,
		FullName: r.FullName,
		Role:     service.WorkspaceRole(r.Role),
		JoinedAt: r.JoinedAt.Time,

		TwoFactorEnabled: r.TwoFactorEnabled.Bool,
		ServiceAccount:   r.Kind == userKindService,
	}
	if r.AvatarUrl.Valid {
		avatar := r.AvatarUrl.String
		m.AvatarURL = &avatar
	}
	return m
}

func (s *membershipStore) LockLive(ctx context.Context, workspaceID, userID uuid.UUID) (service.Member, error) {
	r, err := s.queries(ctx).LockLiveWorkspaceMember(ctx, sqlc.LockLiveWorkspaceMemberParams{
		WorkspaceID: toPgUUID(workspaceID),
		UserID:      toPgUUID(userID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Member{}, service.ErrMembershipNotFound
		}
		return service.Member{}, err
	}
	return toMember(&r), nil
}

func (s *membershipStore) SetRole(ctx context.Context, workspaceID, userID uuid.UUID, role service.WorkspaceRole) error {
	n, err := s.queries(ctx).SetWorkspaceMembershipRole(ctx, sqlc.SetWorkspaceMembershipRoleParams{
		WorkspaceID: toPgUUID(workspaceID),
		UserID:      toPgUUID(userID),
		Role:        sqlc.WorkspaceRole(role),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrMembershipNotFound
	}
	return nil
}

func (s *membershipStore) Remove(ctx context.Context, workspaceID, userID uuid.UUID) error {
	n, err := s.queries(ctx).RemoveWorkspaceMembership(ctx, sqlc.RemoveWorkspaceMembershipParams{
		WorkspaceID: toPgUUID(workspaceID),
		UserID:      toPgUUID(userID),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrMembershipNotFound
	}
	return nil
}

// HoldsManagerRole reports whether userID is an owner or admin of any live
// workspace (Slice 4.5).
func (s *membershipStore) HoldsManagerRole(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.queries(ctx).HoldsManagerRole(ctx, toPgUUID(userID))
}

// userKindService is users.kind for a service account (Slice 8.1).
const userKindService = "service"
