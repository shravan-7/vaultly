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

// vaultGrantLiveIdx keeps one unrevoked grant per person per vault.
const vaultGrantLiveIdx = "vault_memberships_live_idx"

type vaultGrantStore struct {
	pool *database.Pool
}

// NewVaultGrantStore returns a service.VaultGrantStore backed by postgres/sqlc.
func NewVaultGrantStore(pool *database.Pool) service.VaultGrantStore {
	return &vaultGrantStore{pool: pool}
}

func (s *vaultGrantStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toVaultGrant(g *sqlc.VaultMembership) service.VaultGrant {
	out := service.VaultGrant{
		ID:          uuid.UUID(g.ID.Bytes),
		WorkspaceID: uuid.UUID(g.WorkspaceID.Bytes),
		VaultID:     uuid.UUID(g.VaultID.Bytes),
		UserID:      uuid.UUID(g.UserID.Bytes),
		GrantedBy:   uuid.UUID(g.GrantedBy.Bytes),
		ExpiresAt:   optTime(g.ExpiresAt),
		CreatedAt:   g.CreatedAt.Time,
	}
	if g.AccessRequestID.Valid {
		id := uuid.UUID(g.AccessRequestID.Bytes)
		out.AccessRequestID = &id
	}
	out.GroupID = fromOptUUID(g.GroupID)
	return out
}

func optTimestamptz(t *service.VaultGrant) pgtype.Timestamptz {
	if t.ExpiresAt == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t.ExpiresAt, Valid: true}
}

func optAvatar(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func (s *vaultGrantStore) LockUnrevoked(ctx context.Context, vaultID, userID uuid.UUID) (service.VaultGrant, error) {
	g, err := s.queries(ctx).LockUnrevokedVaultGrant(ctx, sqlc.LockUnrevokedVaultGrantParams{
		VaultID: toPgUUID(vaultID), UserID: toPgUUID(userID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.VaultGrant{}, service.ErrVaultGrantNotFound
	}
	if err != nil {
		return service.VaultGrant{}, err
	}
	return toVaultGrant(&g), nil
}

func (s *vaultGrantStore) Create(ctx context.Context, g *service.VaultGrant) (service.VaultGrant, error) {
	row, err := s.queries(ctx).CreateVaultGrant(ctx, sqlc.CreateVaultGrantParams{
		WorkspaceID:     toPgUUID(g.WorkspaceID),
		VaultID:         toPgUUID(g.VaultID),
		UserID:          toPgUUID(g.UserID),
		GrantedBy:       toPgUUID(g.GrantedBy),
		ExpiresAt:       optTimestamptz(g),
		AccessRequestID: optUUID(g.AccessRequestID),
	})
	if err != nil {
		// A concurrent grant to the same person won the one-grant index.
		if idx, ok := uniqueViolation(err); ok && idx == vaultGrantLiveIdx {
			return service.VaultGrant{}, service.ErrVaultGrantExists
		}
		return service.VaultGrant{}, err
	}
	return toVaultGrant(&row), nil
}

func (s *vaultGrantStore) Revoke(ctx context.Context, id uuid.UUID) error {
	n, err := s.queries(ctx).RevokeVaultGrant(ctx, toPgUUID(id))
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrVaultGrantNotFound
	}
	return nil
}

func (s *vaultGrantStore) ListWorkspace(ctx context.Context, workspaceID uuid.UUID, f *service.GrantFilter, limit, offset int) ([]service.GrantOverview, int, error) {
	q := s.queries(ctx)
	expiring := pgtype.Timestamptz{}
	if f.ExpiringBefore != nil {
		expiring = pgtype.Timestamptz{Time: *f.ExpiringBefore, Valid: true}
	}
	total, err := q.CountWorkspaceVaultGrants(ctx, sqlc.CountWorkspaceVaultGrantsParams{
		WorkspaceID: toPgUUID(workspaceID), VaultID: optUUID(f.VaultID), UserID: optUUID(f.UserID), ExpiringBefore: expiring,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.ListWorkspaceVaultGrants(ctx, sqlc.ListWorkspaceVaultGrantsParams{
		WorkspaceID: toPgUUID(workspaceID), VaultID: optUUID(f.VaultID), UserID: optUUID(f.UserID), ExpiringBefore: expiring,
		PageLimit: int32(limit), PageOffset: int32(offset), //nolint:gosec // bounded by the caller's page size
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]service.GrantOverview, len(rows))
	for i := range rows {
		r := &rows[i]
		g := toVaultGrant(&sqlc.VaultMembership{
			ID: r.ID, WorkspaceID: toPgUUID(workspaceID), VaultID: r.VaultID, UserID: r.UserID, GrantedBy: r.GrantedBy,
			ExpiresAt: r.ExpiresAt, AccessRequestID: r.AccessRequestID, CreatedAt: r.CreatedAt, GroupID: r.GroupID,
		})
		out[i] = service.GrantOverview{
			VaultGrantView: service.VaultGrantView{
				VaultGrant: g, Email: r.Email, FullName: r.FullName, AvatarURL: optAvatar(r.AvatarUrl),
				Role: service.WorkspaceRole(r.Role), GrantedByEmail: r.GrantedByEmail, GroupName: r.GroupName.String,
			},
			VaultName: r.VaultName,
		}
	}
	return out, int(total), nil
}

func (s *vaultGrantStore) LockAllFor(ctx context.Context, workspaceID, userID uuid.UUID) error {
	q := s.queries(ctx)
	if _, err := q.LockGroupMembershipsForUser(ctx, sqlc.LockGroupMembershipsForUserParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	}); err != nil {
		return err
	}
	_, err := q.LockVaultGrantsForUser(ctx, sqlc.LockVaultGrantsForUserParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	return err
}

func (s *vaultGrantStore) RevokeAllFor(ctx context.Context, workspaceID, userID uuid.UUID) (int, error) {
	q := s.queries(ctx)
	if err := q.LeaveGroups(ctx, sqlc.LeaveGroupsParams{WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID)}); err != nil {
		return 0, err
	}
	n, err := q.RevokeVaultGrantsForUser(ctx, sqlc.RevokeVaultGrantsForUserParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	return int(n), err
}

func (s *vaultGrantStore) ListLive(ctx context.Context, workspaceID, vaultID uuid.UUID) ([]service.VaultGrantView, error) {
	rows, err := s.queries(ctx).ListLiveVaultGrants(ctx, sqlc.ListLiveVaultGrantsParams{
		VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.VaultGrantView, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.VaultGrantView{
			VaultGrant: service.VaultGrant{
				ID: uuid.UUID(r.ID.Bytes), WorkspaceID: workspaceID, VaultID: vaultID,
				UserID: uuid.UUID(r.UserID.Bytes), GrantedBy: uuid.UUID(r.GrantedBy.Bytes),
				ExpiresAt: optTime(r.ExpiresAt), CreatedAt: r.CreatedAt.Time, GroupID: fromOptUUID(r.GroupID),
			},
			Email: r.Email, FullName: r.FullName, AvatarURL: optAvatar(r.AvatarUrl),
			Role: service.WorkspaceRole(r.Role), GrantedByEmail: r.GrantedByEmail, GroupName: r.GroupName.String,
		}
	}
	return out, nil
}

func (s *vaultGrantStore) ListFullAccess(ctx context.Context, workspaceID uuid.UUID) ([]service.Member, error) {
	rows, err := s.queries(ctx).ListFullAccessMembers(ctx, toPgUUID(workspaceID))
	if err != nil {
		return nil, err
	}
	out := make([]service.Member, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.Member{
			UserID: uuid.UUID(r.UserID.Bytes), Email: r.Email, FullName: r.FullName,
			AvatarURL: optAvatar(r.AvatarUrl), Role: service.WorkspaceRole(r.Role), JoinedAt: r.JoinedAt.Time,
		}
	}
	return out, nil
}

func (s *vaultGrantStore) SetExpiry(ctx context.Context, id uuid.UUID, expiresAt *time.Time) (service.VaultGrant, error) {
	g, err := s.queries(ctx).SetVaultGrantExpiry(ctx, sqlc.SetVaultGrantExpiryParams{
		ID: toPgUUID(id), ExpiresAt: optTimestamptz(&service.VaultGrant{ExpiresAt: expiresAt}),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.VaultGrant{}, service.ErrVaultGrantNotFound
	}
	if err != nil {
		return service.VaultGrant{}, err
	}
	return toVaultGrant(&g), nil
}

func (s *vaultGrantStore) LockDue(ctx context.Context, limit int) ([]service.EndingGrant, error) {
	rows, err := s.queries(ctx).LockDueVaultGrants(ctx, int32(limit)) //nolint:gosec // a small constant batch size
	if err != nil {
		return nil, err
	}
	out := make([]service.EndingGrant, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = endingGrant(&sqlc.VaultMembership{
			ID: r.ID, WorkspaceID: r.WorkspaceID, VaultID: r.VaultID, UserID: r.UserID, GrantedBy: r.GrantedBy,
			ExpiresAt: r.ExpiresAt, AccessRequestID: r.AccessRequestID, CreatedAt: r.CreatedAt,
		}, r.VaultName, r.WorkspaceName, r.Email)
		out[i].Notify = r.Notify
	}
	return out, nil
}

func (s *vaultGrantStore) ClaimWarnings(ctx context.Context, limit int) ([]service.EndingGrant, error) {
	rows, err := s.queries(ctx).ClaimVaultGrantWarnings(ctx, int32(limit)) //nolint:gosec // a small constant batch size
	if err != nil {
		return nil, err
	}
	out := make([]service.EndingGrant, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = endingGrant(&sqlc.VaultMembership{
			ID: r.ID, WorkspaceID: r.WorkspaceID, VaultID: r.VaultID, UserID: r.UserID, GrantedBy: r.GrantedBy,
			ExpiresAt: r.ExpiresAt, AccessRequestID: r.AccessRequestID, CreatedAt: r.CreatedAt,
		}, r.VaultName, r.WorkspaceName, r.Email)
		out[i].Notify = true
	}
	return out, nil
}

func endingGrant(g *sqlc.VaultMembership, vaultName, workspaceName, email string) service.EndingGrant {
	return service.EndingGrant{
		VaultGrant: toVaultGrant(g), VaultName: vaultName, WorkspaceName: workspaceName, Email: email,
	}
}

func (s *vaultGrantStore) ExpireRequest(ctx context.Context, requestID uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).ExpireApprovedAccessRequest(ctx, toPgUUID(requestID))
	return n > 0, err
}

func (s *vaultGrantStore) SetRequestExpiry(ctx context.Context, requestID uuid.UUID, expiresAt *time.Time) error {
	_, err := s.queries(ctx).SetAccessRequestGrantExpiry(ctx, sqlc.SetAccessRequestGrantExpiryParams{
		ID: toPgUUID(requestID), GrantExpiresAt: optTimestamptz(&service.VaultGrant{ExpiresAt: expiresAt}),
	})
	return err
}
