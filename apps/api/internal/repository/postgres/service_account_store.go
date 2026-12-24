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

// serviceAccountStore is the postgres adapter for
// service.ServiceAccountStore (Slice 8.1, ADR-065).
type serviceAccountStore struct {
	pool *database.Pool
}

// NewServiceAccountStore creates a ServiceAccountStore backed by postgres.
func NewServiceAccountStore(pool *database.Pool) service.ServiceAccountStore {
	return &serviceAccountStore{pool: pool}
}

func (s *serviceAccountStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *serviceAccountStore) Create(ctx context.Context, workspaceID uuid.UUID, name string, role service.WorkspaceRole, createdBy uuid.UUID) (uuid.UUID, error) {
	q := s.queries(ctx)
	id, err := q.CreateServiceAccountUser(ctx, sqlc.CreateServiceAccountUserParams{
		Email:    uuid.NewString() + "@" + service.ServiceAccountEmailDomain,
		FullName: name,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if saErr := q.CreateServiceAccount(ctx, sqlc.CreateServiceAccountParams{
		UserID: id, WorkspaceID: toPgUUID(workspaceID), CreatedBy: toPgUUID(createdBy),
	}); saErr != nil {
		return uuid.Nil, saErr
	}
	_, err = q.AddWorkspaceMembership(ctx, sqlc.AddWorkspaceMembershipParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: id, Role: sqlc.WorkspaceRole(role), InvitedBy: toPgUUID(createdBy),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, service.ErrWorkspaceNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.UUID(id.Bytes), nil
}

func (s *serviceAccountStore) List(ctx context.Context, workspaceID uuid.UUID) ([]service.ServiceAccount, error) {
	rows, err := s.queries(ctx).ListServiceAccounts(ctx, toPgUUID(workspaceID))
	if err != nil {
		return nil, err
	}
	out := make([]service.ServiceAccount, len(rows))
	for i := range rows {
		out[i] = toServiceAccount(&rows[i])
	}
	return out, nil
}

func (s *serviceAccountStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (service.ServiceAccount, error) {
	r, err := s.queries(ctx).GetServiceAccount(ctx, sqlc.GetServiceAccountParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(id),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ServiceAccount{}, service.ErrServiceAccountNotFound
	}
	if err != nil {
		return service.ServiceAccount{}, err
	}
	row := sqlc.ListServiceAccountsRow(r)
	return toServiceAccount(&row), nil
}

func (s *serviceAccountStore) Lock(ctx context.Context, workspaceID, id uuid.UUID) error {
	_, err := s.queries(ctx).LockServiceAccount(ctx, sqlc.LockServiceAccountParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(id),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrServiceAccountNotFound
	}
	return err
}

// NameTaken locks the workspace's names for the transaction first, so the
// answer holds until the caller's create or rename commits.
func (s *serviceAccountStore) NameTaken(ctx context.Context, workspaceID uuid.UUID, name string, except uuid.UUID) (bool, error) {
	if err := s.queries(ctx).LockServiceAccountNames(ctx, toPgUUID(workspaceID)); err != nil {
		return false, err
	}
	n, err := s.queries(ctx).CountServiceAccountNamed(ctx, sqlc.CountServiceAccountNamedParams{
		WorkspaceID: toPgUUID(workspaceID), FullName: name, ExceptID: toPgUUID(except),
	})
	return n > 0, err
}

func (s *serviceAccountStore) Rename(ctx context.Context, id uuid.UUID, name string) error {
	return s.queries(ctx).RenameServiceAccount(ctx, sqlc.RenameServiceAccountParams{UserID: toPgUUID(id), FullName: name})
}

func (s *serviceAccountStore) SetRole(ctx context.Context, workspaceID, id uuid.UUID, role service.WorkspaceRole) error {
	n, err := s.queries(ctx).SetWorkspaceMembershipRole(ctx, sqlc.SetWorkspaceMembershipRoleParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(id), Role: sqlc.WorkspaceRole(role),
	})
	if err == nil && n == 0 {
		return service.ErrServiceAccountNotFound
	}
	return err
}

func (s *serviceAccountStore) Delete(ctx context.Context, workspaceID, id uuid.UUID) (tokens, grants int, err error) {
	q := s.queries(ctx)
	pid, wid := toPgUUID(id), toPgUUID(workspaceID)
	nTokens, err := q.RevokeAllServiceAccountTokens(ctx, pid)
	if err != nil {
		return 0, 0, err
	}
	if leaveErr := q.LeaveGroups(ctx, sqlc.LeaveGroupsParams{WorkspaceID: wid, UserID: pid}); leaveErr != nil {
		return 0, 0, leaveErr
	}
	nGrants, err := q.RevokeVaultGrantsForUser(ctx, sqlc.RevokeVaultGrantsForUserParams{WorkspaceID: wid, UserID: pid})
	if err != nil {
		return 0, 0, err
	}
	if _, err := q.RemoveWorkspaceMembership(ctx, sqlc.RemoveWorkspaceMembershipParams{WorkspaceID: wid, UserID: pid}); err != nil {
		return 0, 0, err
	}
	if err := q.SoftDeleteServiceAccount(ctx, pid); err != nil {
		return 0, 0, err
	}
	if err := q.SoftDeleteServiceAccountUser(ctx, pid); err != nil {
		return 0, 0, err
	}
	return int(nTokens), int(nGrants), nil
}

func (s *serviceAccountStore) CreateToken(ctx context.Context, t *service.NewServiceToken) (service.ServiceToken, error) {
	row, err := s.queries(ctx).CreateServiceAccountToken(ctx, sqlc.CreateServiceAccountTokenParams{
		ServiceAccountID: toPgUUID(t.ServiceAccountID), WorkspaceID: toPgUUID(t.WorkspaceID),
		Name: t.Name, TokenHash: t.Hash, Prefix: t.Prefix,
		ExpiresAt: toPgOptTime(t.ExpiresAt), CreatedBy: toPgUUID(t.CreatedBy),
	})
	if err != nil {
		return service.ServiceToken{}, err
	}
	return toServiceToken(&row, ""), nil
}

func (s *serviceAccountStore) ListTokens(ctx context.Context, workspaceID, id uuid.UUID) ([]service.ServiceToken, error) {
	rows, err := s.queries(ctx).ListServiceAccountTokens(ctx, sqlc.ListServiceAccountTokensParams{
		ServiceAccountID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.ServiceToken, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = toServiceToken(&sqlc.ServiceAccountToken{
			ID: r.ID, ServiceAccountID: r.ServiceAccountID, WorkspaceID: r.WorkspaceID, Name: r.Name,
			Prefix: r.Prefix, ExpiresAt: r.ExpiresAt, LastUsedAt: r.LastUsedAt, CreatedAt: r.CreatedAt,
			RevokedAt: r.RevokedAt,
		}, r.CreatedByName)
	}
	return out, nil
}

func (s *serviceAccountStore) RevokeToken(ctx context.Context, workspaceID, id, tokenID uuid.UUID) (service.ServiceToken, error) {
	row, err := s.queries(ctx).RevokeServiceAccountToken(ctx, sqlc.RevokeServiceAccountTokenParams{
		ID: toPgUUID(tokenID), ServiceAccountID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ServiceToken{}, service.ErrServiceTokenNotFound
	}
	if err != nil {
		return service.ServiceToken{}, err
	}
	return toServiceToken(&row, ""), nil
}

func (s *serviceAccountStore) Authenticate(ctx context.Context, hash []byte) (service.ServiceTokenIdentity, error) {
	r, err := s.queries(ctx).AuthenticateServiceAccountToken(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ServiceTokenIdentity{}, service.ErrInvalidServiceToken
	}
	if err != nil {
		return service.ServiceTokenIdentity{}, err
	}
	return service.ServiceTokenIdentity{
		TokenID: uuid.UUID(r.ID.Bytes), ServiceAccountID: uuid.UUID(r.ServiceAccountID.Bytes),
		WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes),
	}, nil
}

func (s *serviceAccountStore) Touch(ctx context.Context, tokenID uuid.UUID) error {
	return s.queries(ctx).TouchServiceAccountToken(ctx, toPgUUID(tokenID))
}

func toServiceToken(r *sqlc.ServiceAccountToken, createdByName string) service.ServiceToken {
	return service.ServiceToken{
		ID: uuid.UUID(r.ID.Bytes), ServiceAccountID: uuid.UUID(r.ServiceAccountID.Bytes),
		WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Name: r.Name, Prefix: r.Prefix,
		ExpiresAt: optTime(r.ExpiresAt), LastUsedAt: optTime(r.LastUsedAt), RevokedAt: optTime(r.RevokedAt),
		CreatedAt: r.CreatedAt.Time, CreatedByName: createdByName,
	}
}

func toServiceAccount(r *sqlc.ListServiceAccountsRow) service.ServiceAccount {
	return service.ServiceAccount{
		ID: uuid.UUID(r.UserID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Name: r.FullName,
		Role: service.WorkspaceRole(r.Role), CreatedAt: r.CreatedAt.Time, CreatedByName: r.CreatedByName,
		LiveTokens: int(r.LiveTokens), VaultGrants: int(r.VaultGrants), LastUsedAt: optTime(r.LastUsedAt),
	}
}
