package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type shareStore struct {
	pool *database.Pool
}

// NewShareLinkStore returns a service.ShareLinkStore backed by postgres.
func NewShareLinkStore(pool *database.Pool) service.ShareLinkStore {
	return &shareStore{pool: pool}
}

func (s *shareStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func optInt(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true} //nolint:gosec // bounded by ShareMaxViewsLimit
}

func fromOptInt(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func toShareLink(l *sqlc.ShareLink) service.ShareLink {
	return service.ShareLink{
		ID:              uuid.UUID(l.ID.Bytes),
		WorkspaceID:     uuid.UUID(l.WorkspaceID.Bytes),
		SecretID:        uuid.UUID(l.SecretID.Bytes),
		SecretVersionID: uuid.UUID(l.SecretVersionID.Bytes),
		PasswordHash:    l.PasswordHash.String,
		HasPassword:     l.PasswordHash.Valid,
		MaxViews:        fromOptInt(l.MaxViews),
		ViewCount:       int(l.ViewCount),
		ExpiresAt:       l.ExpiresAt.Time,
		RevokedAt:       optTime(l.RevokedAt),
		CreatedBy:       uuid.UUID(l.CreatedBy.Bytes),
		CreatedAt:       l.CreatedAt.Time,
		LastViewedAt:    optTime(l.LastViewedAt),
		NotifyOnView:    l.NotifyOnView,
		Recipient:       l.Recipient,
		FailedUnlocks:   int(l.FailedUnlocks),
		SecretLive:      true,
	}
}

// Create inserts a link while holding its creator's access in place. Run it
// in a transaction, so the locks last until the insert commits. It locks
// in the order every membership and grant change does (membership, then
// grant; ADR-044 §6), so it can't deadlock with them:
//   - the creator's membership, shared (ShareLockLiveWorkspaceMembership):
//     a removal or role change at the same time either waits and then sees
//     the new link, or has already committed, and then the creator is no
//     longer a member (ErrWorkspaceForbidden) or the re-check below fails;
//   - their live grant to the vault, if any, shared: a revoke waits too;
//   - then whether they can still open the vault, under those locks
//     (ErrVaultAccessDenied otherwise), which catches an admin demoted
//     between the service's first check and here.
func (s *shareStore) Create(ctx context.Context, rec *service.NewShareLinkRecord) (service.ShareLink, error) {
	q := s.queries(ctx)
	if _, err := q.ShareLockLiveWorkspaceMembership(ctx, sqlc.ShareLockLiveWorkspaceMembershipParams{
		WorkspaceID: toPgUUID(rec.WorkspaceID),
		UserID:      toPgUUID(rec.CreatedBy),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShareLink{}, service.ErrWorkspaceForbidden
		}
		return service.ShareLink{}, err
	}
	if _, err := q.ShareLockLiveVaultGrants(ctx, sqlc.ShareLockLiveVaultGrantsParams{
		VaultID: toPgUUID(rec.VaultID), UserID: toPgUUID(rec.CreatedBy),
	}); err != nil {
		return service.ShareLink{}, err
	}
	canOpen, err := q.GetVaultAccess(ctx, sqlc.GetVaultAccessParams{
		VaultID: toPgUUID(rec.VaultID), WorkspaceID: toPgUUID(rec.WorkspaceID), UserID: toPgUUID(rec.CreatedBy),
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return service.ShareLink{}, service.ErrVaultNotFound
	case err != nil:
		return service.ShareLink{}, err
	case !canOpen:
		return service.ShareLink{}, service.ErrVaultAccessDenied
	}
	l, err := q.CreateShareLink(ctx, sqlc.CreateShareLinkParams{
		WorkspaceID:     toPgUUID(rec.WorkspaceID),
		SecretID:        toPgUUID(rec.SecretID),
		SecretVersionID: toPgUUID(rec.SecretVersionID),
		TokenHash:       rec.TokenHash,
		PasswordHash:    optNonEmpty(rec.PasswordHash),
		MaxViews:        optInt(rec.MaxViews),
		ExpiresAt:       pgtype.Timestamptz{Time: rec.ExpiresAt, Valid: true},
		CreatedBy:       toPgUUID(rec.CreatedBy),
		NotifyOnView:    rec.NotifyOnView,
		Recipient:       rec.Recipient,
	})
	if err != nil {
		return service.ShareLink{}, err
	}
	return toShareLink(&l), nil
}

func (s *shareStore) GetByTokenHash(ctx context.Context, tokenHash string) (service.ShareLink, error) {
	q := s.queries(ctx)
	r, err := q.GetShareLinkByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShareLink{}, service.ErrShareLinkNotFound
		}
		return service.ShareLink{}, err
	}
	link := toShareLink(&sqlc.ShareLink{
		ID: r.ID, WorkspaceID: r.WorkspaceID, SecretID: r.SecretID, SecretVersionID: r.SecretVersionID,
		TokenHash: r.TokenHash, PasswordHash: r.PasswordHash, MaxViews: r.MaxViews, ViewCount: r.ViewCount,
		ExpiresAt: r.ExpiresAt, RevokedAt: r.RevokedAt, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt,
		LastViewedAt: r.LastViewedAt, NotifyOnView: r.NotifyOnView, FailedUnlocks: r.FailedUnlocks,
	})
	link.WorkspaceName = r.WorkspaceName
	link.SharerName = r.SharerName
	link.SecretType = service.SecretType(r.SecretType)
	link.SecretLabel = r.SecretLabel
	link.VaultID = uuid.UUID(r.VaultID.Bytes)
	link.SecretLive = r.SecretLive
	v, err := q.GetSecretVersionByID(ctx, sqlc.GetSecretVersionByIDParams{ID: r.SecretVersionID, WorkspaceID: r.WorkspaceID})
	if err != nil {
		return service.ShareLink{}, err
	}
	link.VersionNumber = int(v.VersionNumber)
	return link, nil
}

func (s *shareStore) RecordFailedUnlock(ctx context.Context, id uuid.UUID) (int, error) {
	n, err := s.queries(ctx).RecordShareLinkFailedUnlock(ctx, sqlc.RecordShareLinkFailedUnlockParams{
		ID: toPgUUID(id), LifetimeMax: service.ShareUnlockLifetimeMax,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, service.ErrShareLinkLifetimeLocked
		}
		return 0, err
	}
	return int(n), nil
}

func (s *shareStore) ConsumeView(ctx context.Context, id uuid.UUID) (int, time.Time, error) {
	r, err := s.queries(ctx).ConsumeShareLinkView(ctx, sqlc.ConsumeShareLinkViewParams{
		ID: toPgUUID(id), UnlockCap: service.ShareUnlockLifetimeMax,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, time.Time{}, service.ErrShareLinkUnusable
		}
		return 0, time.Time{}, err
	}
	return int(r.ViewCount), r.LastViewedAt.Time, nil
}

// RecordView inserts the view's history row and, with keepNewest > 0, prunes
// the rows beyond that many. Run it in the transaction that spent the view.
func (s *shareStore) RecordView(ctx context.Context, linkID uuid.UUID, v *service.ShareView, keepNewest int) error {
	q := s.queries(ctx)
	var ip *netip.Addr
	if addr, err := netip.ParseAddr(v.IP); err == nil {
		addr = addr.Unmap()
		ip = &addr
	}
	if err := q.RecordShareLinkView(ctx, sqlc.RecordShareLinkViewParams{
		ShareLinkID: toPgUUID(linkID),
		ViewedAt:    pgtype.Timestamptz{Time: v.ViewedAt, Valid: true},
		IpAddress:   ip,
		UserAgent:   optNonEmpty(v.UserAgent),
	}); err != nil {
		return err
	}
	if keepNewest <= 0 {
		return nil
	}
	_, err := q.PruneShareLinkViews(ctx, sqlc.PruneShareLinkViewsParams{
		ShareLinkID: toPgUUID(linkID),
		KeepNewest:  int32(keepNewest), //nolint:gosec // service.ShareViewHistoryMax
	})
	return err
}

func (s *shareStore) ListViews(ctx context.Context, linkID uuid.UUID, after *service.AuditCursor, limit int) ([]service.ShareView, error) {
	arg := sqlc.ListShareLinkViewsParams{ShareLinkID: toPgUUID(linkID), PageLimit: int32(limit)} //nolint:gosec // service.ShareViewsPageSize + 1
	if after != nil {
		arg.AfterAt = pgtype.Timestamptz{Time: after.CreatedAt, Valid: true}
		arg.AfterID = toPgUUID(after.ID)
	}
	rows, err := s.queries(ctx).ListShareLinkViews(ctx, arg)
	if err != nil {
		return nil, err
	}
	out := make([]service.ShareView, len(rows))
	for i := range rows {
		out[i] = service.ShareView{
			ID: uuid.UUID(rows[i].ID.Bytes), ViewedAt: rows[i].ViewedAt.Time,
			IP: rows[i].IpAddress, UserAgent: rows[i].UserAgent.String,
		}
	}
	return out, nil
}

func (s *shareStore) ClaimOpenedNotice(ctx context.Context, linkID uuid.UUID) (*service.ShareOpenedNotice, error) {
	r, err := s.queries(ctx).ClaimShareLinkOpenedNotice(ctx, toPgUUID(linkID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil //nolint:nilnil // nothing to send is not an error
		}
		return nil, err
	}
	return &service.ShareOpenedNotice{CreatorEmail: r.CreatorEmail, SecretLabel: r.SecretLabel}, nil
}

func (s *shareStore) List(ctx context.Context, workspaceID, viewerID uuid.UUID, secretID, createdBy *uuid.UUID, status service.ShareStatusFilter, search string, limit, offset int) (service.ShareLinkPage, error) {
	var stateFilter pgtype.Text
	if status != service.ShareStatusAll {
		stateFilter = pgtype.Text{String: string(status), Valid: true}
	}
	rows, err := customPlanQueries(ctx, s.pool).ListShareLinks(ctx, sqlc.ListShareLinksParams{
		WorkspaceID: toPgUUID(workspaceID),
		ViewerID:    toPgUUID(viewerID),
		SecretID:    optUUID(secretID),
		CreatedBy:   optUUID(createdBy),
		Status:      stateFilter,
		Search:      escapeLike(search),
		UnlockCap:   service.ShareUnlockLifetimeMax,
		PageLimit:   int32(limit),  //nolint:gosec // bounded by pagination.MaxPerPage
		PageOffset:  int32(offset), //nolint:gosec // page and perPage are both clamped (pagination.MaxPage)
	})
	if err != nil {
		return service.ShareLinkPage{}, err
	}
	page := service.ShareLinkPage{Links: make([]service.ShareLink, len(rows))}
	for i := range rows {
		r := &rows[i]
		page.Links[i] = service.ShareLink{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes),
			SecretID: uuid.UUID(r.SecretID.Bytes), SecretVersionID: uuid.UUID(r.SecretVersionID.Bytes),
			VaultID: uuid.UUID(r.VaultID.Bytes), SecretLabel: r.SecretLabel, VersionNumber: int(r.VersionNumber),
			MaxViews: fromOptInt(r.MaxViews), ViewCount: int(r.ViewCount), ExpiresAt: r.ExpiresAt.Time,
			RevokedAt: optTime(r.RevokedAt), CreatedBy: uuid.UUID(r.CreatedBy.Bytes), CreatedAt: r.CreatedAt.Time,
			LastViewedAt: optTime(r.LastViewedAt), NotifyOnView: r.NotifyOnView, FailedUnlocks: int(r.FailedUnlocks),
			Recipient:  r.Recipient,
			SecretLive: r.SecretLive, HasPassword: r.PasswordProtected,
			CreatorName: r.CreatorName, CreatorEmail: r.CreatorEmail,
		}
		page.Total = int(r.TotalCount)
	}
	return page, nil
}

func (s *shareStore) GetVisible(ctx context.Context, workspaceID, viewerID, id uuid.UUID) (service.ShareLink, error) {
	r, err := s.queries(ctx).GetVisibleShareLink(ctx, sqlc.GetVisibleShareLinkParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(viewerID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShareLink{}, service.ErrShareLinkNotFound
		}
		return service.ShareLink{}, err
	}
	return service.ShareLink{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes),
		SecretID: uuid.UUID(r.SecretID.Bytes), SecretVersionID: uuid.UUID(r.SecretVersionID.Bytes),
		VaultID: uuid.UUID(r.VaultID.Bytes), SecretLabel: r.SecretLabel, VersionNumber: int(r.VersionNumber),
		MaxViews: fromOptInt(r.MaxViews), ViewCount: int(r.ViewCount), ExpiresAt: r.ExpiresAt.Time,
		RevokedAt: optTime(r.RevokedAt), CreatedBy: uuid.UUID(r.CreatedBy.Bytes), CreatedAt: r.CreatedAt.Time,
		LastViewedAt: optTime(r.LastViewedAt), NotifyOnView: r.NotifyOnView, FailedUnlocks: int(r.FailedUnlocks),
		Recipient:  r.Recipient,
		SecretLive: r.SecretLive, HasPassword: r.PasswordProtected,
	}, nil
}

func (s *shareStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (service.ShareLink, error) {
	r, err := s.queries(ctx).GetShareLink(ctx, sqlc.GetShareLinkParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShareLink{}, service.ErrShareLinkNotFound
		}
		return service.ShareLink{}, err
	}
	link := toShareLink(&sqlc.ShareLink{
		ID: r.ID, WorkspaceID: r.WorkspaceID, SecretID: r.SecretID, SecretVersionID: r.SecretVersionID,
		PasswordHash: r.PasswordHash, MaxViews: r.MaxViews, ViewCount: r.ViewCount, ExpiresAt: r.ExpiresAt,
		RevokedAt: r.RevokedAt, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt,
	})
	link.SecretLabel = r.SecretLabel
	link.VaultID = uuid.UUID(r.VaultID.Bytes)
	link.PasswordHash = "" // not needed outside the public lookup
	return link, nil
}

func (s *shareStore) Revoke(ctx context.Context, workspaceID, id uuid.UUID) error {
	n, err := s.queries(ctx).RevokeShareLink(ctx, sqlc.RevokeShareLinkParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrShareLinkNotFound
	}
	return nil
}

// RevokeAllBy revokes the still-usable links createdBy made in the
// workspace that f selects, and returns them. Run it in a transaction: the links are locked
// first, so a view being spent at the same time lands before or after.
func (s *shareStore) RevokeAllBy(ctx context.Context, workspaceID, createdBy uuid.UUID, f service.ShareRevokeFilter) ([]service.ShareLink, error) {
	q := s.queries(ctx)
	rows, err := q.LockUsableShareLinksByCreator(ctx, sqlc.LockUsableShareLinksByCreatorParams{
		WorkspaceID:    toPgUUID(workspaceID),
		CreatedBy:      toPgUUID(createdBy),
		VaultID:        optUUID(f.VaultID),
		LostAccessOnly: f.LostAccessOnly,
	})
	if err != nil {
		return nil, err
	}
	links := make([]service.ShareLink, len(rows))
	for i := range rows {
		r := &rows[i]
		if _, err := q.RevokeShareLink(ctx, sqlc.RevokeShareLinkParams{ID: r.ID, WorkspaceID: toPgUUID(workspaceID)}); err != nil {
			return nil, err
		}
		links[i] = service.ShareLink{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: workspaceID, VaultID: uuid.UUID(r.VaultID.Bytes),
			SecretID: uuid.UUID(r.SecretID.Bytes), SecretLabel: r.SecretLabel, ViewCount: int(r.ViewCount),
			CreatedBy: createdBy,
		}
	}
	return links, nil
}
