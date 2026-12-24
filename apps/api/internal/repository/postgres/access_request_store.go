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

// accessRequestPendingIdx keeps one pending request per person per vault.
const accessRequestPendingIdx = "access_requests_one_pending_idx"

type accessRequestStore struct {
	pool *database.Pool
}

// NewAccessRequestStore returns a service.AccessRequestStore backed by
// postgres/sqlc.
func NewAccessRequestStore(pool *database.Pool) service.AccessRequestStore {
	return &accessRequestStore{pool: pool}
}

func (s *accessRequestStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

// toAccessRequest maps a request row plus its joined names.
func toAccessRequest(r *sqlc.AccessRequest, vaultName, requesterEmail, requesterName, reviewerEmail string) service.AccessRequest {
	out := service.AccessRequest{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes),
		VaultName: vaultName, RequesterID: uuid.UUID(r.RequesterID.Bytes), RequesterEmail: requesterEmail,
		RequesterName: requesterName, Message: r.Message, Status: service.AccessRequestStatus(r.Status),
		ReviewerEmail: reviewerEmail, ReviewedAt: optTime(r.ReviewedAt), GrantExpiresAt: optTime(r.GrantExpiresAt),
		RejectionReason: r.RejectionReason, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
	}
	if r.ReviewedBy.Valid {
		by := uuid.UUID(r.ReviewedBy.Bytes)
		out.ReviewedBy = &by
	}
	return out
}

func optTimePtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func (s *accessRequestStore) Create(ctx context.Context, workspaceID, vaultID, requesterID uuid.UUID, message string) (service.AccessRequest, error) {
	r, err := s.queries(ctx).CreateAccessRequest(ctx, sqlc.CreateAccessRequestParams{
		WorkspaceID: toPgUUID(workspaceID), VaultID: toPgUUID(vaultID), RequesterID: toPgUUID(requesterID), Message: message,
	})
	if err != nil {
		if idx, ok := uniqueViolation(err); ok && idx == accessRequestPendingIdx {
			return service.AccessRequest{}, service.ErrAccessRequestDuplicate
		}
		return service.AccessRequest{}, err
	}
	return toAccessRequest(&r, "", "", "", ""), nil
}

func (s *accessRequestStore) CountSince(ctx context.Context, requesterID uuid.UUID, since time.Time) (int, error) {
	n, err := s.queries(ctx).CountRecentAccessRequests(ctx, sqlc.CountRecentAccessRequestsParams{
		RequesterID: toPgUUID(requesterID), Since: pgtype.Timestamptz{Time: since, Valid: true},
	})
	return int(n), err
}

func (s *accessRequestStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (service.AccessRequest, error) {
	r, err := s.queries(ctx).GetAccessRequest(ctx, sqlc.GetAccessRequestParams{ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.AccessRequest{}, service.ErrAccessRequestNotFound
	}
	if err != nil {
		return service.AccessRequest{}, err
	}
	row := sqlc.AccessRequest{
		ID: r.ID, WorkspaceID: r.WorkspaceID, VaultID: r.VaultID, RequesterID: r.RequesterID, Message: r.Message,
		Status: r.Status, ReviewedBy: r.ReviewedBy, ReviewedAt: r.ReviewedAt, GrantExpiresAt: r.GrantExpiresAt,
		RejectionReason: r.RejectionReason, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	return toAccessRequest(&row, r.VaultName, r.RequesterEmail, r.RequesterName, r.ReviewerEmail), nil
}

func (s *accessRequestStore) Decide(ctx context.Context, workspaceID, id uuid.UUID, d *service.AccessRequestDecision) error {
	_, err := s.queries(ctx).DecideAccessRequest(ctx, sqlc.DecideAccessRequestParams{
		Status: sqlc.AccessRequestStatus(d.Status), ReviewedBy: toPgUUID(d.ReviewedBy),
		GrantExpiresAt: optTimePtr(d.GrantExpiresAt), RejectionReason: d.Reason,
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrAccessRequestNotPending
	}
	return err
}

func (s *accessRequestStore) Withdraw(ctx context.Context, workspaceID, id, requesterID uuid.UUID) error {
	_, err := s.queries(ctx).WithdrawAccessRequest(ctx, sqlc.WithdrawAccessRequestParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), RequesterID: toPgUUID(requesterID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrAccessRequestNotPending
	}
	return err
}

func (s *accessRequestStore) List(ctx context.Context, workspaceID uuid.UUID, f service.AccessRequestFilter, limit, offset int) (service.AccessRequestPage, error) {
	params := sqlc.ListAccessRequestsParams{
		WorkspaceID: toPgUUID(workspaceID),
		RequesterID: optUUID(f.RequesterID),
		Decided:     f.Decided,
		PageLimit:   int32(limit),  //nolint:gosec // bounded by pagination.MaxPerPage
		PageOffset:  int32(offset), //nolint:gosec // page and perPage are both clamped (pagination.MaxPage)
	}
	if f.Status != "" {
		params.Status = sqlc.NullAccessRequestStatus{AccessRequestStatus: sqlc.AccessRequestStatus(f.Status), Valid: true}
	}
	rows, err := s.queries(ctx).ListAccessRequests(ctx, params)
	if err != nil {
		return service.AccessRequestPage{}, err
	}
	page := service.AccessRequestPage{Requests: make([]service.AccessRequest, len(rows))}
	for i := range rows {
		r := &rows[i]
		row := sqlc.AccessRequest{
			ID: r.ID, WorkspaceID: r.WorkspaceID, VaultID: r.VaultID, RequesterID: r.RequesterID, Message: r.Message,
			Status: r.Status, ReviewedBy: r.ReviewedBy, ReviewedAt: r.ReviewedAt, GrantExpiresAt: r.GrantExpiresAt,
			RejectionReason: r.RejectionReason, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		page.Requests[i] = toAccessRequest(&row, r.VaultName, r.RequesterEmail, r.RequesterName, r.ReviewerEmail)
		page.Total = int(r.TotalCount)
	}
	return page, nil
}
