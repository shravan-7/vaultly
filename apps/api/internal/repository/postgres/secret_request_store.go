package postgres

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type secretRequestStore struct {
	pool *database.Pool
}

// NewSecretRequestStore returns a service.SecretRequestStore backed by postgres.
func NewSecretRequestStore(pool *database.Pool) service.SecretRequestStore {
	return &secretRequestStore{pool: pool}
}

func (s *secretRequestStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toSecretRequest(r *sqlc.SecretRequest) service.SecretRequest {
	return service.SecretRequest{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes),
		Type: service.SecretType(r.Type), Label: r.Label, Message: r.Message, CreatedBy: uuid.UUID(r.CreatedBy.Bytes),
		CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time,
	}
}

func (s *secretRequestStore) Create(ctx context.Context, rec *service.NewSecretRequest) (service.SecretRequest, error) {
	r, err := s.queries(ctx).CreateSecretRequest(ctx, sqlc.CreateSecretRequestParams{
		WorkspaceID: toPgUUID(rec.WorkspaceID), VaultID: toPgUUID(rec.VaultID), Type: sqlc.SecretType(rec.Type),
		Label: rec.Label, Message: rec.Message, TokenHash: rec.TokenHash, CreatedBy: toPgUUID(rec.CreatedBy),
		ExpiresAt: toPgOptTime(&rec.ExpiresAt),
	})
	if err != nil {
		return service.SecretRequest{}, err
	}
	return toSecretRequest(&r), nil
}

func (s *secretRequestStore) ByToken(ctx context.Context, tokenHash string) (service.SecretRequest, error) {
	r, err := s.queries(ctx).GetSecretRequestByToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.SecretRequest{}, service.ErrSecretRequestNotFound
	}
	if err != nil {
		return service.SecretRequest{}, err
	}
	out := toSecretRequest(&r.SecretRequest)
	out.VaultName, out.WorkspaceName, out.AskerName = r.VaultName, r.WorkspaceName, r.AskerName
	out.AskerEmail, out.Usable = r.AskerEmail, r.Usable
	return out, nil
}

func (s *secretRequestStore) Answer(ctx context.Context, id uuid.UUID) error {
	n, err := s.queries(ctx).AnswerSecretRequest(ctx, toPgUUID(id))
	if err == nil && n == 0 {
		return service.ErrSecretRequestEnded
	}
	return err
}

func (s *secretRequestStore) ListOpen(ctx context.Context, workspaceID, viewerID uuid.UUID, createdBy *uuid.UUID, limit, offset int) (service.SecretRequestPage, error) {
	if limit > math.MaxInt32 || offset > math.MaxInt32 {
		return service.SecretRequestPage{Requests: []service.SecretRequest{}}, nil // past any page
	}
	rows, err := s.queries(ctx).ListOpenSecretRequests(ctx, sqlc.ListOpenSecretRequestsParams{
		WorkspaceID: toPgUUID(workspaceID), CreatedBy: optUUID(createdBy), ViewerID: toPgUUID(viewerID),
		PageLimit: int32(limit), PageOffset: int32(offset), //nolint:gosec // capped by pagination
	})
	if err != nil {
		return service.SecretRequestPage{}, err
	}
	page := service.SecretRequestPage{Requests: make([]service.SecretRequest, len(rows))}
	for i := range rows {
		page.Requests[i] = toSecretRequest(&rows[i].SecretRequest)
		page.Requests[i].VaultName, page.Requests[i].AskerName = rows[i].VaultName, rows[i].AskerName
		page.Total = int(rows[i].Total)
	}
	return page, nil
}

func (s *secretRequestStore) Withdraw(ctx context.Context, workspaceID, id uuid.UUID, createdBy *uuid.UUID) (service.SecretRequest, error) {
	r, err := s.queries(ctx).WithdrawSecretRequest(ctx, sqlc.WithdrawSecretRequestParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), CreatedBy: optUUID(createdBy),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.SecretRequest{}, service.ErrSecretRequestNotFound
	}
	if err != nil {
		return service.SecretRequest{}, err
	}
	return toSecretRequest(&r), nil
}
