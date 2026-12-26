package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type auditStore struct {
	pool *database.Pool
}

// NewAuditStore returns a service.AuditStore backed by postgres. Record
// enlists in the caller's transaction, so an audited change and its record
// commit or roll back together.
func NewAuditStore(pool *database.Pool) service.AuditStore {
	return &auditStore{pool: pool}
}

func (s *auditStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func optUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return toPgUUID(*id)
}

func fromOptUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := uuid.UUID(id.Bytes)
	return &v
}

func optNonEmpty(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

// requestIP is the caller's address, nil when there is none.
func requestIP(info service.RequestInfo) *netip.Addr {
	addr, err := netip.ParseAddr(info.IP)
	if err != nil {
		return nil
	}
	return &addr
}

func (s *auditStore) Record(ctx context.Context, e *service.AuditEvent) error {
	meta := withTokenID(ctx, e)
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("encode audit metadata: %w", err)
	}
	info := service.RequestInfoFrom(ctx)
	return s.queries(ctx).InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		WorkspaceID:   toPgUUID(e.WorkspaceID),
		ActorID:       optUUID(e.ActorID),
		ActorLabel:    optNonEmpty(e.ActorLabel),
		Action:        e.Action,
		ResourceType:  e.ResourceType,
		ResourceID:    optUUID(e.ResourceID),
		ResourceLabel: optNonEmpty(e.ResourceLabel),
		IpAddress:     requestIP(info),
		UserAgent:     optNonEmpty(info.UserAgent),
		Metadata:      metaJSON,
	})
}

// withTokenID is e's metadata, plus the token a service account acted
// with when it is the actor (Slice 8.1, ADR-065), so every entry it causes
// says which of its tokens did it.
func withTokenID(ctx context.Context, e *service.AuditEvent) map[string]any {
	meta := make(map[string]any, len(e.Metadata)+1)
	maps.Copy(meta, e.Metadata)
	if a, ok := service.ActorFrom(ctx); ok && a.TokenID != nil && e.ActorID != nil && *e.ActorID == a.UserID {
		meta[service.AuditMetaTokenID] = a.TokenID.String()
	}
	return meta
}

func (s *auditStore) List(ctx context.Context, workspaceID uuid.UUID, f *service.AuditFilter, after *service.AuditCursor, limit int) ([]service.AuditEntry, error) {
	params := sqlc.ListAuditLogsParams{
		WorkspaceID:  toPgUUID(workspaceID),
		ActorID:      optUUID(f.ActorID),
		ResourceID:   optUUID(f.ResourceID),
		ResourceType: optNonEmpty(f.ResourceType),
		Action:       optNonEmpty(f.Action),
		VaultID:      optUUID(f.VaultID),
		SubjectID:    optUUID(f.SubjectID),
		FromTime:     toPgOptTime(f.From),
		ToTime:       toPgOptTime(f.To),
		PageLimit:    int32(limit), //nolint:gosec // bounded by AuditMaxLimit+1
	}
	if after != nil {
		params.CursorTime = pgtype.Timestamptz{Time: after.CreatedAt, Valid: true}
		params.CursorID = toPgUUID(after.ID)
	}
	rows, err := customPlanQueries(ctx, s.pool).ListAuditLogs(ctx, params)
	if err != nil {
		return nil, err
	}
	out := make([]service.AuditEntry, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.AuditEntry{
			ID:            uuid.UUID(r.ID.Bytes),
			WorkspaceID:   uuid.UUID(r.WorkspaceID.Bytes),
			ActorID:       fromOptUUID(r.ActorID),
			ActorEmail:    r.ActorEmail.String,
			Action:        r.Action,
			ResourceType:  r.ResourceType,
			ResourceID:    fromOptUUID(r.ResourceID),
			ResourceLabel: r.ResourceLabel.String,
			IPAddress:     r.IpAddress,
			UserAgent:     r.UserAgent.String,
			Metadata:      r.Metadata,
			CreatedAt:     r.CreatedAt.Time,
		}
	}
	return out, nil
}

func (s *auditStore) Actors(ctx context.Context, workspaceID uuid.UUID) ([]service.AuditActor, error) {
	rows, err := s.queries(ctx).ListAuditActors(ctx, toPgUUID(workspaceID))
	if err != nil {
		return nil, err
	}
	out := make([]service.AuditActor, len(rows))
	for i := range rows {
		out[i] = service.AuditActor{ID: uuid.UUID(rows[i].ActorID.Bytes), Email: rows[i].ActorEmail.String}
	}
	return out, nil
}

func (s *auditStore) KnownSecrets(ctx context.Context, workspaceID, actorID uuid.UUID, limit, offset int) (service.KnownSecretPage, error) {
	if limit > math.MaxInt32 || offset > math.MaxInt32 {
		return service.KnownSecretPage{Secrets: []service.KnownSecret{}}, nil // past any page
	}
	rows, err := s.queries(ctx).ListKnownSecrets(ctx, sqlc.ListKnownSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), ActorID: toPgUUID(actorID),
		PageLimit: int32(limit), PageOffset: int32(offset), //nolint:gosec // checked above
	})
	if err != nil {
		return service.KnownSecretPage{}, err
	}
	page := service.KnownSecretPage{Secrets: make([]service.KnownSecret, len(rows))}
	for i := range rows {
		page.Secrets[i] = toKnownSecret(&rows[i])
		page.Total, page.ToChange = int(rows[i].Total), int(rows[i].ToChange)
	}
	return page, nil
}

func (s *auditStore) KnownSecret(ctx context.Context, workspaceID, actorID, secretID uuid.UUID) (service.KnownSecret, error) {
	rows, err := s.queries(ctx).ListKnownSecrets(ctx, sqlc.ListKnownSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), ActorID: toPgUUID(actorID), OnlySecret: toPgUUID(secretID), PageLimit: 1,
	})
	if err != nil {
		return service.KnownSecret{}, err
	}
	if len(rows) == 0 {
		return service.KnownSecret{}, service.ErrSecretNotFound
	}
	return toKnownSecret(&rows[0]), nil
}

func toKnownSecret(r *sqlc.ListKnownSecretsRow) service.KnownSecret {
	return service.KnownSecret{
		ID: uuid.UUID(r.ID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes), VaultName: r.VaultName,
		Label: r.Label, Type: service.SecretType(r.Type), Trashed: r.Trashed, VaultTrashed: r.VaultTrashed,
		KnownAt: r.KnownAt.Time, Changed: r.Changed, MarkedDone: r.MarkedDone,
	}
}
