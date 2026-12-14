package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/service"
)

type vaultExportStore struct {
	pool *database.Pool
}

// NewVaultExportStore returns a service.VaultExportStore backed by postgres
// (Slice 6.6).
func NewVaultExportStore(pool *database.Pool) service.VaultExportStore {
	return &vaultExportStore{pool: pool}
}

func (s *vaultExportStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toVaultExport(r *sqlc.VaultExport) service.VaultExport {
	e := service.VaultExport{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes),
		RequestedBy: uuid.UUID(r.RequestedBy.Bytes), Format: r.Format, Status: r.Status,
		FileName: r.FileName.String, SizeBytes: r.SizeBytes.Int64, SecretCount: int(r.SecretCount.Int32),
		CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time, ReadyAt: optTime(r.ReadyAt),
		StorageKey: r.StorageKey.String,
	}
	return e
}

func (s *vaultExportStore) Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, format string) (service.VaultExport, error) {
	if err := s.queries(ctx).FailStalePendingExports(ctx, sqlc.FailStalePendingExportsParams{
		VaultID: toPgUUID(vaultID), RequestedBy: toPgUUID(userID),
	}); err != nil {
		return service.VaultExport{}, err
	}
	r, err := s.queries(ctx).CreateVaultExport(ctx, sqlc.CreateVaultExportParams{
		WorkspaceID: toPgUUID(workspaceID), VaultID: toPgUUID(vaultID), RequestedBy: toPgUUID(userID), Format: format,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return service.VaultExport{}, service.ErrExportInProgress
	}
	if err != nil {
		return service.VaultExport{}, err
	}
	return toVaultExport(&r), nil
}

func (s *vaultExportStore) Get(ctx context.Context, id uuid.UUID) (service.VaultExport, error) {
	r, err := s.queries(ctx).GetVaultExport(ctx, toPgUUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.VaultExport{}, service.ErrExportNotFound
	}
	if err != nil {
		return service.VaultExport{}, err
	}
	return toVaultExport(&r), nil
}

func (s *vaultExportStore) List(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) ([]service.VaultExport, error) {
	rows, err := s.queries(ctx).ListVaultExports(ctx, sqlc.ListVaultExportsParams{
		WorkspaceID: toPgUUID(workspaceID), VaultID: toPgUUID(vaultID), RequestedBy: toPgUUID(userID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.VaultExport, len(rows))
	for i := range rows {
		out[i] = toVaultExport(&rows[i])
	}
	return out, nil
}

func (s *vaultExportStore) MarkReady(ctx context.Context, e *service.VaultExport) (bool, error) {
	n, err := s.queries(ctx).MarkVaultExportReady(ctx, sqlc.MarkVaultExportReadyParams{
		ID: toPgUUID(e.ID), StorageKey: pgtype.Text{String: e.StorageKey, Valid: true},
		FileName:    pgtype.Text{String: e.FileName, Valid: true},
		SizeBytes:   pgtype.Int8{Int64: e.SizeBytes, Valid: true},
		SecretCount: pgtype.Int4{Int32: clampInt32(e.SecretCount), Valid: true},
	})
	return n == 1, err
}

func (s *vaultExportStore) MarkFailed(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).MarkVaultExportFailed(ctx, toPgUUID(id))
	return n == 1, err
}

func (s *vaultExportStore) RevertReady(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).RevertVaultExportReady(ctx, toPgUUID(id))
	return n == 1, err
}

func (s *vaultExportStore) ListExpired(ctx context.Context, limit int) ([]service.ExpiredExport, error) {
	rows, err := s.queries(ctx).ListExpiredVaultExports(ctx, clampInt32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]service.ExpiredExport, len(rows))
	for i := range rows {
		id := uuid.UUID(rows[i].ID.Bytes)
		// The key is computed, not read: a file stored before a failed
		// status update has no storage_key but must still go.
		out[i] = service.ExpiredExport{ID: id, StorageKey: export.Key(id.String(), rows[i].Format)}
	}
	return out, nil
}

func (s *vaultExportStore) Delete(ctx context.Context, id uuid.UUID) error {
	return s.queries(ctx).DeleteVaultExport(ctx, toPgUUID(id))
}

func (s *vaultExportStore) Context(ctx context.Context, id uuid.UUID) (service.ExportContext, error) {
	r, err := s.queries(ctx).VaultExportContext(ctx, toPgUUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ExportContext{}, service.ErrExportNotFound
	}
	if err != nil {
		return service.ExportContext{}, err
	}
	return service.ExportContext{RequesterEmail: r.RequesterEmail, VaultName: r.VaultName, WorkspaceName: r.WorkspaceName}, nil
}

func (s *vaultExportStore) ExportableSecrets(ctx context.Context, workspaceID, vaultID uuid.UUID) ([]service.SealedExportSecret, error) {
	rows, err := s.queries(ctx).ListExportableSecrets(ctx, sqlc.ListExportableSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), VaultID: toPgUUID(vaultID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SealedExportSecret, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.SealedExportSecret{
			ID: uuid.UUID(r.ID.Bytes), VersionID: uuid.UUID(r.VersionID.Bytes), Type: r.Type, Label: r.Label,
			Description: r.Description, Tags: r.Tags, EnvironmentTag: r.EnvironmentTag, Status: r.Status,
			ExpiresAt: optTime(r.ExpiresAt), VersionNumber: int(r.VersionNumber), FieldsEnc: r.FieldsEnc,
		}
	}
	return out, nil
}
