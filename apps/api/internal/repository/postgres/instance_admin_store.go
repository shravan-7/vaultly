package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// instanceAdminStore is the postgres adapter for service.InstanceAdminStore
// (Slice 9.3). It writes the instance audit log only through the owner's
// function (twoFactorResetStore.RecordInstance with an actor id), so it
// runs on the app's pool.
type instanceAdminStore struct {
	*twoFactorResetStore
}

// NewInstanceAdminStore creates an InstanceAdminStore backed by postgres.
func NewInstanceAdminStore(pool *database.Pool) service.InstanceAdminStore {
	return &instanceAdminStore{twoFactorResetStore: &twoFactorResetStore{pool: pool}}
}

func (s *instanceAdminStore) ListUsers(ctx context.Context, filter service.InstanceUserFilter, limit, offset int) (service.InstanceUserPage, error) {
	qs := s.queries(ctx)
	rows, err := qs.ListInstanceUsers(ctx, sqlc.ListInstanceUsersParams{
		Q: filter.Q, SsoUnlinked: filter.SSOUnlinked,
		PageSize: int32(min(limit, 1000)), PageOffset: int32(min(offset, 1<<30)), //nolint:gosec // bounded
	})
	if err != nil {
		return service.InstanceUserPage{}, err
	}
	total, err := qs.CountInstanceUsers(ctx, sqlc.CountInstanceUsersParams{Q: filter.Q, SsoUnlinked: filter.SSOUnlinked})
	if err != nil {
		return service.InstanceUserPage{}, err
	}
	page := service.InstanceUserPage{Users: make([]service.InstanceUser, len(rows)), Total: int(total)}
	for i := range rows {
		r := &rows[i]
		page.Users[i] = service.InstanceUser{
			ID: uuid.UUID(r.ID.Bytes), Email: r.Email, FullName: r.FullName, CreatedAt: r.CreatedAt.Time,
			EmailVerified: r.EmailVerifiedAt.Valid, HasPassword: r.HasPassword, Providers: r.Providers,
			TOTPEnabled: r.TotpEnabled, EmailOTPEnabled: r.EmailOtpEnabled, PasskeysEnabled: r.PasskeysEnabled, IsInstanceAdmin: r.IsInstanceAdmin,
			DisabledAt: optTime(r.DisabledAt), LastSeenAt: optTime(r.LastSeenAt), Workspaces: r.Workspaces, OwnedWorkspaces: r.OwnedWorkspaces,
		}
	}
	return page, nil
}

func (s *instanceAdminStore) SetDisabled(ctx context.Context, userID uuid.UUID, disabled bool) (bool, error) {
	n, err := s.queries(ctx).SetUserDisabled(ctx, sqlc.SetUserDisabledParams{ID: toPgUUID(userID), Disabled: disabled})
	return n > 0, err
}

func (s *instanceAdminStore) LockAdmins(ctx context.Context) error {
	return s.queries(ctx).LockInstanceAdmins(ctx)
}

func (s *instanceAdminStore) SetAdmin(ctx context.Context, userID uuid.UUID, admin bool) (bool, error) {
	n, err := s.queries(ctx).SetInstanceAdmin(ctx, sqlc.SetInstanceAdminParams{ID: toPgUUID(userID), Admin: admin})
	return n > 0, err
}

func (s *instanceAdminStore) ListAudit(ctx context.Context, before *service.InstanceAuditCursor, limit int) ([]service.InstanceAuditEntry, error) {
	arg := sqlc.ListInstanceAuditLogsParams{PageSize: int32(min(limit, 1000))} //nolint:gosec // bounded
	if before != nil {
		arg.BeforeAt = toPgTime(before.At)
		arg.BeforeID = toPgUUID(before.ID)
	}
	rows, err := s.queries(ctx).ListInstanceAuditLogs(ctx, arg)
	if err != nil {
		return nil, err
	}
	out := make([]service.InstanceAuditEntry, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.InstanceAuditEntry{
			ID: uuid.UUID(r.ID.Bytes), ActorLabel: r.ActorLabel, ActorID: fromOptUUID(r.ActorID), Action: r.Action,
			TargetUserID: fromOptUUID(r.TargetUserID), TargetEmail: textOrEmpty(r.TargetEmail), Metadata: r.Metadata,
			CreatedAt: r.CreatedAt.Time,
		}
	}
	return out, nil
}

func textOrEmpty(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}
