package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// inviteOpenIdx is the one-open-invite-per-address index; a violation means
// a concurrent invite to the same address won.
const inviteOpenIdx = "workspace_invites_open_idx"

type inviteStore struct {
	pool *database.Pool
}

// NewInviteStore returns a service.InviteStore backed by postgres/sqlc.
func NewInviteStore(pool *database.Pool) service.InviteStore {
	return &inviteStore{pool: pool}
}

func (s *inviteStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toInvite(r *sqlc.WorkspaceInvite) service.Invite {
	return service.Invite{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Email: r.Email,
		Role: service.WorkspaceRole(r.Role), InvitedBy: uuid.UUID(r.InvitedBy.Bytes),
		ExpiresAt: r.ExpiresAt.Time, AcceptedAt: optTime(r.AcceptedAt), RevokedAt: optTime(r.RevokedAt),
		CreatedAt: r.CreatedAt.Time, AccessDays: fromOptInt(r.AccessDays),
	}
}

func inviteNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrInviteNotFound
	}
	return err
}

func (s *inviteStore) Create(ctx context.Context, rec *service.NewInvite) (service.Invite, error) {
	var days pgtype.Int4
	if rec.Access.Days != nil && len(rec.Access.VaultIDs) > 0 {
		days = pgtype.Int4{Int32: int32(*rec.Access.Days), Valid: true} //nolint:gosec // 1-365
	}
	r, err := s.queries(ctx).CreateInvite(ctx, sqlc.CreateInviteParams{
		WorkspaceID: toPgUUID(rec.WorkspaceID), Email: rec.Email, Role: sqlc.WorkspaceRole(rec.Role),
		TokenHash: rec.TokenHash, InvitedBy: toPgUUID(rec.InvitedBy),
		ExpiresAt: pgtype.Timestamptz{Time: rec.ExpiresAt, Valid: true}, AccessDays: days,
	})
	if err != nil {
		if idx, ok := uniqueViolation(err); ok && idx == inviteOpenIdx {
			return service.Invite{}, service.ErrInviteAlreadyOpen
		}
		return service.Invite{}, err
	}
	inv := toInvite(&r)
	if len(rec.Access.VaultIDs) == 0 {
		return inv, nil
	}
	ids := make([]pgtype.UUID, len(rec.Access.VaultIDs))
	distinct := map[uuid.UUID]bool{}
	for i, id := range rec.Access.VaultIDs {
		ids[i], distinct[id] = toPgUUID(id), true
	}
	n, err := s.queries(ctx).AddInviteVaults(ctx, sqlc.AddInviteVaultsParams{InviteID: r.ID, VaultIds: ids})
	if err != nil {
		return service.Invite{}, err
	}
	if int(n) != len(distinct) {
		return service.Invite{}, service.ErrVaultNotFound
	}
	inv.Vaults, err = s.OpenedVaults(ctx, inv.ID)
	return inv, err
}

func (s *inviteStore) OpenedVaults(ctx context.Context, id uuid.UUID) ([]service.InviteVault, error) {
	byInvite, err := s.vaultsOf(ctx, []pgtype.UUID{toPgUUID(id)})
	return byInvite[id], err
}

// vaultsOf returns the live vaults each invite opens.
func (s *inviteStore) vaultsOf(ctx context.Context, invites []pgtype.UUID) (map[uuid.UUID][]service.InviteVault, error) {
	rows, err := s.queries(ctx).ListInviteVaults(ctx, invites)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]service.InviteVault{}
	for i := range rows {
		r := &rows[i]
		id := uuid.UUID(r.InviteID.Bytes)
		out[id] = append(out[id], service.InviteVault{ID: uuid.UUID(r.ID.Bytes), Name: r.Name})
	}
	return out, nil
}

func (s *inviteStore) GetOpenByEmail(ctx context.Context, workspaceID uuid.UUID, email string) (service.Invite, error) {
	r, err := s.queries(ctx).GetOpenInviteByEmail(ctx, sqlc.GetOpenInviteByEmailParams{
		WorkspaceID: toPgUUID(workspaceID), Email: email,
	})
	if err != nil {
		return service.Invite{}, inviteNotFound(err)
	}
	return toInvite(&r), nil
}

func (s *inviteStore) GetOpen(ctx context.Context, workspaceID, id uuid.UUID) (service.Invite, error) {
	r, err := s.queries(ctx).GetOpenInvite(ctx, sqlc.GetOpenInviteParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if err != nil {
		return service.Invite{}, inviteNotFound(err)
	}
	return toInvite(&r), nil
}

func (s *inviteStore) ListOpen(ctx context.Context, workspaceID uuid.UUID) ([]service.Invite, error) {
	rows, err := s.queries(ctx).ListOpenInvites(ctx, toPgUUID(workspaceID))
	if err != nil {
		return nil, err
	}
	ids := make([]pgtype.UUID, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	vaults, err := s.vaultsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]service.Invite, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.Invite{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Email: r.Email,
			Role: service.WorkspaceRole(r.Role), InvitedBy: uuid.UUID(r.InvitedBy.Bytes),
			InviterName: r.InviterName, InviterEmail: r.InviterEmail,
			ExpiresAt: r.ExpiresAt.Time, CreatedAt: r.CreatedAt.Time,
			AccessDays: fromOptInt(r.AccessDays), Vaults: vaults[uuid.UUID(r.ID.Bytes)],
		}
	}
	return out, nil
}

func (s *inviteStore) Revoke(ctx context.Context, workspaceID, id uuid.UUID) error {
	n, err := s.queries(ctx).RevokeInvite(ctx, sqlc.RevokeInviteParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrInviteNotFound
	}
	return nil
}

func (s *inviteStore) RevokeOpenBy(ctx context.Context, workspaceID, invitedBy uuid.UUID, keep []service.WorkspaceRole) (int, error) {
	keepRoles := make([]string, len(keep))
	for i, r := range keep {
		keepRoles[i] = string(r)
	}
	n, err := s.queries(ctx).RevokeOpenInvitesBy(ctx, sqlc.RevokeOpenInvitesByParams{
		WorkspaceID: toPgUUID(workspaceID), InvitedBy: toPgUUID(invitedBy), KeepRoles: keepRoles,
	})
	return int(n), err
}

func (s *inviteStore) RotateToken(ctx context.Context, workspaceID, id, by uuid.UUID, tokenHash string, expiresAt time.Time) (service.Invite, error) {
	r, err := s.queries(ctx).RotateInviteToken(ctx, sqlc.RotateInviteTokenParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), InvitedBy: toPgUUID(by), TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return service.Invite{}, inviteNotFound(err)
	}
	return toInvite(&r), nil
}

func (s *inviteStore) GetByID(ctx context.Context, id uuid.UUID) (service.Invite, string, error) {
	r, err := s.queries(ctx).GetInviteByID(ctx, toPgUUID(id))
	if err != nil {
		return service.Invite{}, "", inviteNotFound(err)
	}
	return service.Invite{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Email: r.Email,
		Role: service.WorkspaceRole(r.Role), InvitedBy: uuid.UUID(r.InvitedBy.Bytes),
		InviterName: r.InviterName, InviterEmail: r.InviterEmail,
		ExpiresAt: r.ExpiresAt.Time, AcceptedAt: optTime(r.AcceptedAt), RevokedAt: optTime(r.RevokedAt),
		CreatedAt: r.CreatedAt.Time, AccessDays: fromOptInt(r.AccessDays),
		WorkspaceName: r.WorkspaceName, WorkspaceDeleted: r.WorkspaceDeleted, InviterDisabled: r.InviterDisabled,
	}, r.TokenHash, nil
}

func (s *inviteStore) GetByTokenHash(ctx context.Context, tokenHash string) (service.Invite, error) {
	r, err := s.queries(ctx).GetInviteByTokenHash(ctx, tokenHash)
	if err != nil {
		return service.Invite{}, inviteNotFound(err)
	}
	return service.Invite{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Email: r.Email,
		Role: service.WorkspaceRole(r.Role), InvitedBy: uuid.UUID(r.InvitedBy.Bytes),
		InviterName: r.InviterName, InviterEmail: r.InviterEmail,
		ExpiresAt: r.ExpiresAt.Time, AcceptedAt: optTime(r.AcceptedAt), RevokedAt: optTime(r.RevokedAt),
		CreatedAt: r.CreatedAt.Time, AccessDays: fromOptInt(r.AccessDays),
		WorkspaceName: r.WorkspaceName, WorkspaceDeleted: r.WorkspaceDeleted, InviterDisabled: r.InviterDisabled,
	}, nil
}

func (s *inviteStore) Accept(ctx context.Context, id, userID uuid.UUID, tokenHash string) error {
	n, err := s.queries(ctx).AcceptInvite(ctx, sqlc.AcceptInviteParams{
		ID: toPgUUID(id), AcceptedBy: toPgUUID(userID), TokenHash: tokenHash,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrInviteNotFound
	}
	return nil
}

func (s *inviteStore) IsLiveMemberByEmail(ctx context.Context, workspaceID uuid.UUID, email string) (bool, error) {
	return s.queries(ctx).IsLiveMemberByEmail(ctx, sqlc.IsLiveMemberByEmailParams{
		WorkspaceID: toPgUUID(workspaceID), Email: email,
	})
}
