package postgres

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type secretStore struct {
	pool *database.Pool
}

// NewSecretStore returns a service.SecretStore backed by postgres/sqlc.
func NewSecretStore(pool *database.Pool) service.SecretStore {
	return &secretStore{pool: pool}
}

func (s *secretStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func optTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func toPgOptTime(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// toSecret maps a secret row plus its current version number. GetSecretRow is
// the canonical shape; the other row types convert to it.
func toSecret(r *sqlc.Secret, version int32) service.Secret {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return service.Secret{
		ID:              uuid.UUID(r.ID.Bytes),
		VaultID:         uuid.UUID(r.VaultID.Bytes),
		WorkspaceID:     uuid.UUID(r.WorkspaceID.Bytes),
		Type:            service.SecretType(r.Type),
		Label:           r.Label,
		Description:     r.Description,
		Tags:            tags,
		EnvironmentTag:  service.EnvironmentTag(r.EnvironmentTag),
		Status:          service.EffectiveStatus(service.SecretStatus(r.Status), optTime(r.ExpiresAt), time.Now()),
		ExpiresAt:       optTime(r.ExpiresAt),
		CurrentVersion:  int(version),
		CreatedBy:       uuid.UUID(r.CreatedBy.Bytes),
		CreatedAt:       r.CreatedAt.Time,
		UpdatedAt:       r.UpdatedAt.Time,
		DeletedAt:       optTime(r.DeletedAt),
		OriginID:        fromOptUUID(r.OriginID),
		RotateEveryDays: fromOptInt(r.RotateEveryDays),
		RotatedAt:       r.RotatedAt.Time,
	}
}

func toSecretVersion(v *sqlc.SecretVersion) service.SecretVersion {
	out := service.SecretVersion{
		ID:        uuid.UUID(v.ID.Bytes),
		SecretID:  uuid.UUID(v.SecretID.Bytes),
		Number:    int(v.VersionNumber),
		FieldsEnc: v.FieldsEnc,
		CreatedBy: uuid.UUID(v.CreatedBy.Bytes),
		CreatedAt: v.CreatedAt.Time,
	}
	if v.VersionLabel.Valid {
		label := v.VersionLabel.String
		out.Label = &label
	}
	out.RestoredFromID = fromOptUUID(v.RestoredFromVersionID)
	out.ValuesSince = optTime(v.ValuesSince)
	return out
}

// createParams are a new secret's row and its first version's. The deferred FK
// lets the secret point at the version before that row exists; both commit
// together (the caller runs this in a tx).
func createParams(rec *service.NewSecretRecord) (sqlc.CreateSecretParams, sqlc.CreateSecretVersionParams) {
	secret := sqlc.CreateSecretParams{
		ID:               toPgUUID(rec.ID),
		VaultID:          toPgUUID(rec.VaultID),
		WorkspaceID:      toPgUUID(rec.WorkspaceID),
		Type:             sqlc.SecretType(rec.Type),
		Label:            rec.Label,
		Description:      rec.Description,
		Tags:             rec.Tags,
		EnvironmentTag:   sqlc.EnvironmentTag(rec.EnvironmentTag),
		CurrentVersionID: toPgUUID(rec.VersionID),
		ExpiresAt:        toPgOptTime(rec.ExpiresAt),
		CreatedBy:        toPgUUID(rec.CreatedBy),
		OriginID:         optUUID(rec.OriginID),
		RotateEveryDays:  optInt(rec.RotateEveryDays),
		RotatedAt:        toPgOptTime(rec.RotatedAt),
	}
	version := sqlc.CreateSecretVersionParams{
		ID:            toPgUUID(rec.VersionID),
		SecretID:      toPgUUID(rec.ID),
		WorkspaceID:   toPgUUID(rec.WorkspaceID),
		VersionNumber: 1,
		FieldsEnc:     rec.FieldsEnc,
		CreatedBy:     toPgUUID(rec.CreatedBy),
		ValuesSince:   toPgOptTime(rec.ValuesSince),
	}
	return secret, version
}

func (s *secretStore) Create(ctx context.Context, rec *service.NewSecretRecord) (service.Secret, error) {
	q := s.queries(ctx)
	secret, version := createParams(rec)
	if _, err := q.CreateSecret(ctx, secret); err != nil {
		return service.Secret{}, err
	}
	if _, err := q.CreateSecretVersion(ctx, version); err != nil {
		return service.Secret{}, err
	}
	return s.Get(ctx, service.SecretRef{WorkspaceID: rec.WorkspaceID, VaultID: rec.VaultID, SecretID: rec.ID})
}

func (s *secretStore) CreateMany(ctx context.Context, recs []*service.NewSecretRecord) error {
	secrets := make([]sqlc.CreateSecretsParams, len(recs))
	versions := make([]sqlc.CreateSecretVersionsParams, len(recs))
	for i, rec := range recs {
		secret, version := createParams(rec)
		secrets[i], versions[i] = sqlc.CreateSecretsParams(secret), sqlc.CreateSecretVersionsParams(version)
	}
	q := s.queries(ctx)
	var failed error
	note := func(_ int, err error) { failed = cmp.Or(failed, err) }
	q.CreateSecrets(ctx, secrets).Exec(note)
	if failed != nil {
		return failed
	}
	q.CreateSecretVersions(ctx, versions).Exec(note)
	return failed
}

func nullEnvironmentTag(v service.EnvironmentTag) sqlc.NullEnvironmentTag {
	return sqlc.NullEnvironmentTag{EnvironmentTag: sqlc.EnvironmentTag(v), Valid: v != ""}
}

// listFilter is a SecretFilter as the queries take it: non-nil arrays (NULL
// would make cardinality() NULL and match nothing), and the search escaped.
type listFilter struct {
	types        []string
	environments []string
	statuses     []string
	tags         []string
	search       string
	afterAt      pgtype.Timestamptz
	afterRank    pgtype.Int4
	afterID      pgtype.UUID
	afterLabel   string
}

func toListFilter(f *service.SecretFilter) listFilter {
	lf := listFilter{
		types: []string{}, environments: []string{}, statuses: []string{},
		tags: f.Tags, search: escapeLike(f.Search),
	}
	if lf.tags == nil {
		lf.tags = []string{}
	}
	for _, t := range f.Types {
		lf.types = append(lf.types, string(t))
	}
	for _, e := range f.Environments {
		lf.environments = append(lf.environments, string(e))
	}
	for _, st := range f.Statuses {
		lf.statuses = append(lf.statuses, string(st))
	}
	if f.After != nil {
		lf.afterAt = pgtype.Timestamptz{Time: f.After.UpdatedAt, Valid: true}
		if f.Sort == service.SecretSortExpiry {
			lf.afterAt = pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true}
			if f.After.ExpiresAt != nil {
				lf.afterAt = pgtype.Timestamptz{Time: *f.After.ExpiresAt, Valid: true}
			}
		}
		lf.afterLabel = f.After.Label
		lf.afterRank = pgtype.Int4{Int32: int32(f.After.Rank), Valid: true} //nolint:gosec // 0..3, checked on decode
		lf.afterID = toPgUUID(f.After.ID)
	}
	return lf
}

func (s *secretStore) List(ctx context.Context, workspaceID, vaultID uuid.UUID, f *service.SecretFilter, limit, offset int) (service.SecretPage, error) {
	q := s.queries(ctx)
	lf := toListFilter(f)
	rows, err := q.ListSecrets(ctx, sqlc.ListSecretsParams{
		VaultID:      toPgUUID(vaultID),
		WorkspaceID:  toPgUUID(workspaceID),
		Types:        lf.types,
		Environments: lf.environments,
		Statuses:     lf.statuses,
		ExpiringOnly: f.ExpiringOnly,
		Tags:         lf.tags,
		TagAny:       f.TagAny,
		Search:       lf.search,
		AfterAt:      lf.afterAt,
		AfterRank:    lf.afterRank,
		AfterID:      lf.afterID,
		AfterLabel:   lf.afterLabel,
		Sort:         string(f.Sort),
		PageLimit:    int32(limit),  //nolint:gosec // bounded by pagination.MaxPerPage (+1)
		PageOffset:   int32(offset), //nolint:gosec // page and perPage are both clamped (pagination.MaxPage)
	})
	if err != nil {
		return service.SecretPage{}, err
	}
	page := service.SecretPage{Secrets: make([]service.Secret, len(rows))}
	for i := range rows {
		r := &rows[i]
		page.Secrets[i] = toSecret(&sqlc.Secret{
			ID: r.ID, VaultID: r.VaultID, WorkspaceID: r.WorkspaceID, Type: r.Type, Label: r.Label,
			Description: r.Description, Tags: r.Tags, EnvironmentTag: r.EnvironmentTag,
			CurrentVersionID: r.CurrentVersionID, ExpiresAt: r.ExpiresAt, Status: r.Status,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			DeletedAt:       r.DeletedAt,
			RotateEveryDays: r.RotateEveryDays, RotatedAt: r.RotatedAt,
		}, r.CurrentVersionNumber.Int32)
		page.Secrets[i].SearchRank = int(r.SearchRank)
		page.Total = int(r.TotalCount)
	}
	if len(rows) == 0 && offset > 0 {
		total, err := q.CountSecrets(ctx, sqlc.CountSecretsParams{
			VaultID:      toPgUUID(vaultID),
			WorkspaceID:  toPgUUID(workspaceID),
			Types:        lf.types,
			Environments: lf.environments,
			Statuses:     lf.statuses,
			ExpiringOnly: f.ExpiringOnly,
			Tags:         lf.tags,
			TagAny:       f.TagAny,
			Search:       lf.search,
		})
		if err != nil {
			return service.SecretPage{}, err
		}
		page.Total = int(total)
	}
	return page, nil
}

func (s *secretStore) Search(ctx context.Context, workspaceID, viewerID uuid.UUID, f *service.SecretFilter, limit int) ([]service.SecretSearchResult, error) {
	lf := toListFilter(f)
	rows, err := s.queries(ctx).SearchWorkspaceSecrets(ctx, sqlc.SearchWorkspaceSecretsParams{
		WorkspaceID:   toPgUUID(workspaceID),
		ViewerID:      toPgUUID(viewerID),
		VaultIds:      toPgUUIDs(f.VaultIDs),
		FavoritesOnly: f.FavoritesOnly,
		Types:         lf.types,
		Environments:  lf.environments,
		Statuses:      lf.statuses,
		ExpiringOnly:  f.ExpiringOnly,
		ExpiringDays:  clampInt32(cmp.Or(f.ExpiringDays, int(service.SecretExpiryWarnWindow/(24*time.Hour)))),
		Tags:          lf.tags,
		TagAny:        f.TagAny,
		Search:        lf.search,
		AfterAt:       lf.afterAt,
		AfterRank:     lf.afterRank,
		AfterID:       lf.afterID,
		AfterLabel:    lf.afterLabel,
		Sort:          string(f.Sort),
		PageLimit:     int32(limit), //nolint:gosec // bounded by the handler (+1)
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SecretSearchResult, len(rows))
	for i := range rows {
		r := &rows[i]
		sec := toSecret(&sqlc.Secret{
			ID: r.ID, VaultID: r.VaultID, WorkspaceID: r.WorkspaceID, Type: r.Type, Label: r.Label,
			Description: r.Description, Tags: r.Tags, EnvironmentTag: r.EnvironmentTag,
			CurrentVersionID: r.CurrentVersionID, ExpiresAt: r.ExpiresAt, Status: r.Status,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			DeletedAt:       r.DeletedAt,
			RotateEveryDays: r.RotateEveryDays, RotatedAt: r.RotatedAt,
		}, r.CurrentVersionNumber.Int32)
		sec.SearchRank = int(r.SearchRank)
		out[i] = service.SecretSearchResult{Secret: sec, VaultName: r.VaultName}
	}
	return out, nil
}

func (s *secretStore) Get(ctx context.Context, ref service.SecretRef) (service.Secret, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	r, err := s.queries(ctx).GetSecret(ctx, sqlc.GetSecretParams{
		ID: toPgUUID(id), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Secret{}, service.ErrSecretNotFound
		}
		return service.Secret{}, err
	}
	return toSecret(&r.Secret, r.CurrentVersionNumber.Int32), nil
}

func (s *secretStore) GetWithVersion(ctx context.Context, ref service.SecretRef) (service.Secret, service.SecretVersion, error) {
	r, err := s.queries(ctx).GetSecretWithVersion(ctx, sqlc.GetSecretWithVersionParams{
		ID: toPgUUID(ref.SecretID), VaultID: toPgUUID(ref.VaultID), WorkspaceID: toPgUUID(ref.WorkspaceID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Secret{}, service.SecretVersion{}, service.ErrSecretNotFound
		}
		return service.Secret{}, service.SecretVersion{}, err
	}
	return toSecret(&r.Secret, r.SecretVersion.VersionNumber), toSecretVersion(&r.SecretVersion), nil
}

func (s *secretStore) CurrentVersion(ctx context.Context, ref service.SecretRef) (service.SecretVersion, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	v, err := s.queries(ctx).GetCurrentSecretVersion(ctx, sqlc.GetCurrentSecretVersionParams{
		SecretID: toPgUUID(id), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SecretVersion{}, service.ErrSecretNotFound
		}
		return service.SecretVersion{}, err
	}
	return toSecretVersion(&v), nil
}

func (s *secretStore) LockForUpdate(ctx context.Context, ref service.SecretRef) (service.LockedSecret, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	q := s.queries(ctx)
	r, err := q.LockSecretForUpdate(ctx, sqlc.LockSecretForUpdateParams{
		ID: toPgUUID(id), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.LockedSecret{}, service.ErrSecretNotFound
		}
		return service.LockedSecret{}, err
	}
	// A new statement, so it sees the version committed by whichever edit we
	// waited for (READ COMMITTED takes a fresh snapshot per statement).
	v, err := q.GetSecretVersionByID(ctx, sqlc.GetSecretVersionByIDParams{
		ID: r.CurrentVersionID, WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		return service.LockedSecret{}, err
	}
	return service.LockedSecret{
		Type:             service.SecretType(r.Type),
		CurrentVersionID: uuid.UUID(v.ID.Bytes),
		CurrentVersion:   int(v.VersionNumber),
		CurrentFieldsEnc: v.FieldsEnc,
	}, nil
}

func (s *secretStore) AddVersion(ctx context.Context, rec *service.NewVersionRecord) (service.SecretVersion, error) {
	v, err := s.queries(ctx).CreateSecretVersion(ctx, sqlc.CreateSecretVersionParams{
		ID:                    toPgUUID(rec.ID),
		SecretID:              toPgUUID(rec.SecretID),
		WorkspaceID:           toPgUUID(rec.WorkspaceID),
		VersionNumber:         int32(rec.Number), //nolint:gosec // version counts stay far below 2^31
		FieldsEnc:             rec.FieldsEnc,
		CreatedBy:             toPgUUID(rec.CreatedBy),
		RestoredFromVersionID: optUUID(rec.RestoredFrom),
		ValuesSince:           toPgOptTime(rec.ValuesSince),
	})
	if err != nil {
		return service.SecretVersion{}, err
	}
	return toSecretVersion(&v), nil
}

func (s *secretStore) VersionValues(ctx context.Context, ref service.SecretRef) ([]service.SecretVersion, error) {
	rows, err := s.queries(ctx).ListSecretVersionValues(ctx, sqlc.ListSecretVersionValuesParams{
		SecretID: toPgUUID(ref.SecretID), VaultID: toPgUUID(ref.VaultID), WorkspaceID: toPgUUID(ref.WorkspaceID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SecretVersion, len(rows))
	for i := range rows {
		out[i] = toSecretVersion(&rows[i])
	}
	return out, nil
}

func (s *secretStore) IDsForHealth(ctx context.Context, workspaceID, viewerID uuid.UUID, limit int) ([]uuid.UUID, int, error) {
	rows, err := s.queries(ctx).ListSecretIDsForHealth(ctx, sqlc.ListSecretIDsForHealthParams{
		WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(viewerID),
		PageLimit: int32(limit), //nolint:gosec // a constant
	})
	if err != nil {
		return nil, 0, err
	}
	ids, total := make([]uuid.UUID, len(rows)), 0
	for i := range rows {
		ids[i], total = uuid.UUID(rows[i].ID.Bytes), int(rows[i].TotalCount)
	}
	return ids, total, nil
}

func (s *secretStore) ListForHealth(ctx context.Context, workspaceID uuid.UUID, ids []uuid.UUID) ([]service.SealedSecret, error) {
	rows, err := s.queries(ctx).ListSecretsForHealth(ctx, sqlc.ListSecretsForHealthParams{
		WorkspaceID: toPgUUID(workspaceID), Ids: toPgUUIDs(ids),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SealedSecret, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.SealedSecret{
			Secret: toSecret(&sqlc.Secret{
				ID: r.ID, VaultID: r.VaultID, WorkspaceID: r.WorkspaceID, Type: r.Type, Label: r.Label,
				Description: r.Description, Tags: r.Tags, EnvironmentTag: r.EnvironmentTag,
				CurrentVersionID: r.CurrentVersionID, ExpiresAt: r.ExpiresAt, Status: r.Status,
				CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, DeletedAt: r.DeletedAt,
				RotateEveryDays: r.RotateEveryDays, RotatedAt: r.RotatedAt,
			}, r.CurrentVersionNumber),
			VaultName: r.VaultName, VersionID: uuid.UUID(r.VersionID.Bytes), FieldsEnc: r.FieldsEnc,
		}
	}
	return out, nil
}

func (s *secretStore) Update(ctx context.Context, ref service.SecretRef, u *service.SecretMetadataUpdate) error {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	params := sqlc.UpdateSecretParams{
		Label:           optText(u.Label),
		Description:     optText(u.Description),
		Tags:            u.Tags,
		SetExpiresAt:    u.SetExpiresAt,
		ExpiresAt:       toPgOptTime(u.ExpiresAt),
		SetRotateEvery:  u.SetRotateEvery,
		RotateEveryDays: optInt(u.RotateEveryDays),
		Rotated:         u.Rotated,
		ID:              toPgUUID(id),
		VaultID:         toPgUUID(vaultID),
		WorkspaceID:     toPgUUID(workspaceID),
	}
	if u.EnvironmentTag != nil {
		params.EnvironmentTag = nullEnvironmentTag(*u.EnvironmentTag)
	}
	if u.CurrentVersionID != nil {
		params.CurrentVersionID = toPgUUID(*u.CurrentVersionID)
	}
	return s.queries(ctx).UpdateSecret(ctx, params)
}

func (s *secretStore) ListExpiring(ctx context.Context, workspaceID, viewerID uuid.UUID, limit int) ([]service.ExpiringSecretSummary, error) {
	rows, err := s.queries(ctx).ListExpiringSecrets(ctx, sqlc.ListExpiringSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(viewerID),
		PageLimit: int32(limit), //nolint:gosec // clamped by the service
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.ExpiringSecretSummary, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.ExpiringSecretSummary{
			ID: uuid.UUID(r.ID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes), VaultName: r.VaultName,
			Type: service.SecretType(r.Type), Label: r.Label, ExpiresAt: r.ExpiresAt.Time,
		}
	}
	return out, nil
}

func (s *secretStore) Trash(ctx context.Context, ref service.SecretRef) (int, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	row, err := s.queries(ctx).TrashSecret(ctx, sqlc.TrashSecretParams{
		ID: toPgUUID(id), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		return 0, err
	}
	if row.Trashed == 0 {
		return 0, service.ErrSecretNotFound
	}
	return int(row.RevokedLinks), nil
}

func (s *secretStore) Move(ctx context.Context, ref service.SecretRef, to uuid.UUID) (int, error) {
	row, err := s.queries(ctx).MoveSecret(ctx, sqlc.MoveSecretParams{
		ID: toPgUUID(ref.SecretID), VaultID: toPgUUID(ref.VaultID), WorkspaceID: toPgUUID(ref.WorkspaceID), ToVaultID: toPgUUID(to),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23001" { // tenancy_fixed
		return 0, service.ErrVaultNotFound
	}
	if err != nil {
		return 0, err
	}
	if row.Moved == 0 {
		return 0, service.ErrSecretNotFound
	}
	return int(row.RevokedLinks), nil
}

func (s *secretStore) VaultOf(ctx context.Context, workspaceID, secretID uuid.UUID) (uuid.UUID, error) {
	id, err := s.queries(ctx).GetSecretVault(ctx, sqlc.GetSecretVaultParams{ID: toPgUUID(secretID), WorkspaceID: toPgUUID(workspaceID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, service.ErrSecretNotFound
	}
	return uuid.UUID(id.Bytes), err
}

func (s *secretStore) Restore(ctx context.Context, ref service.SecretRef) error {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	n, err := s.queries(ctx).RestoreSecret(ctx, sqlc.RestoreSecretParams{
		ID: toPgUUID(id), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrSecretNotFound
	}
	return nil
}

func (s *secretStore) ListVersions(ctx context.Context, ref service.SecretRef, f *service.SecretVersionFilter) ([]service.SecretVersion, error) {
	workspaceID, vaultID, secretID := ref.WorkspaceID, ref.VaultID, ref.SecretID
	rows, err := s.queries(ctx).ListSecretVersions(ctx, sqlc.ListSecretVersionsParams{
		SecretID: toPgUUID(secretID), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
		LabelQ: escapeLike(f.Q), CreatedFrom: toPgOptTime(f.From), CreatedTo: toPgOptTime(f.To),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SecretVersion, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = toSecretVersion(&sqlc.SecretVersion{
			ID: r.ID, SecretID: r.SecretID, VersionNumber: r.VersionNumber, VersionLabel: r.VersionLabel,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, RestoredFromVersionID: r.RestoredFromVersionID,
		})
		out[i].RestoredFromNumber = fromOptInt(r.RestoredFromNumber)
		out[i].CreatedByEmail = r.CreatedByEmail
	}
	return out, nil
}

func (s *secretStore) GetVersion(ctx context.Context, ref service.SecretRef, versionID uuid.UUID) (service.SecretVersion, error) {
	workspaceID, vaultID, secretID := ref.WorkspaceID, ref.VaultID, ref.SecretID
	r, err := s.queries(ctx).GetSecretVersion(ctx, sqlc.GetSecretVersionParams{
		ID: toPgUUID(versionID), SecretID: toPgUUID(secretID), VaultID: toPgUUID(vaultID), WorkspaceID: toPgUUID(workspaceID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SecretVersion{}, service.ErrSecretVersionNotFound
		}
		return service.SecretVersion{}, err
	}
	v := toSecretVersion(&sqlc.SecretVersion{
		ID: r.ID, SecretID: r.SecretID, WorkspaceID: r.WorkspaceID, VersionNumber: r.VersionNumber,
		VersionLabel: r.VersionLabel, FieldsEnc: r.FieldsEnc, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt,
		RestoredFromVersionID: r.RestoredFromVersionID,
	})
	v.RestoredFromNumber = fromOptInt(r.RestoredFromNumber)
	v.CreatedByEmail = r.CreatedByEmail
	return v, nil
}

func (s *secretStore) SetVersionLabel(ctx context.Context, ref service.SecretRef, versionID uuid.UUID, label *string) error {
	workspaceID, vaultID, secretID := ref.WorkspaceID, ref.VaultID, ref.SecretID
	n, err := s.queries(ctx).SetSecretVersionLabel(ctx, sqlc.SetSecretVersionLabelParams{
		VersionLabel: optText(label),
		ID:           toPgUUID(versionID),
		SecretID:     toPgUUID(secretID),
		VaultID:      toPgUUID(vaultID),
		WorkspaceID:  toPgUUID(workspaceID),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrSecretVersionNotFound
	}
	return nil
}

func (s *secretStore) Tags(ctx context.Context, workspaceID, userID uuid.UUID) ([]service.TagCount, error) {
	rows, err := s.queries(ctx).ListWorkspaceTags(ctx, sqlc.ListWorkspaceTagsParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.TagCount, len(rows))
	for i, r := range rows {
		out[i] = service.TagCount{Tag: r.Tag, Count: int(r.SecretCount)}
	}
	return out, nil
}

type secretExpiryStore struct {
	pool *database.Pool
}

// SecretExpiryStore is what the daily expiry job needs: expiring secrets and
// claiming the warnings (Slice 5.3).
type SecretExpiryStore interface {
	service.SecretExpiryStore
	service.SecretExpiryWarningStore
}

// NewSecretExpiryStore returns the store behind the daily expiry job.
func NewSecretExpiryStore(pool *database.Pool) SecretExpiryStore {
	return &secretExpiryStore{pool: pool}
}

func (s *secretExpiryStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *secretExpiryStore) ClaimWarnings(ctx context.Context, limit int) ([]service.ExpiringSecret, error) {
	rows, err := s.queries(ctx).ClaimSecretExpiryWarnings(ctx, int32(limit)) //nolint:gosec // a small constant batch size
	if err != nil {
		return nil, err
	}
	out := make([]service.ExpiringSecret, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.ExpiringSecret{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes),
			CreatedBy: uuid.UUID(r.CreatedBy.Bytes), ExpiresAt: r.ExpiresAt.Time,
			Label: r.Label, VaultName: r.VaultName, WorkspaceName: r.WorkspaceName,
		}
	}
	return out, nil
}

func (s *secretExpiryStore) ClaimRotations(ctx context.Context, limit int) ([]service.ExpiringSecret, error) {
	rows, err := s.queries(ctx).ClaimSecretRotationReminders(ctx, int32(limit)) //nolint:gosec // a small constant batch size
	if err != nil {
		return nil, err
	}
	out := make([]service.ExpiringSecret, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.ExpiringSecret{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes),
			CreatedBy: uuid.UUID(r.CreatedBy.Bytes), ExpiresAt: r.DueAt.Time,
			Label: r.Label, VaultName: r.VaultName, WorkspaceName: r.WorkspaceName,
		}
	}
	return out, nil
}

func (s *secretExpiryStore) Recipients(ctx context.Context, sec *service.ExpiringSecret) ([]service.ExpiryRecipient, error) {
	rows, err := s.queries(ctx).ListSecretExpiryRecipients(ctx, sqlc.ListSecretExpiryRecipientsParams{
		WorkspaceID: toPgUUID(sec.WorkspaceID), VaultID: toPgUUID(sec.VaultID), CreatedBy: toPgUUID(sec.CreatedBy),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.ExpiryRecipient, len(rows))
	for i := range rows {
		out[i] = service.ExpiryRecipient{UserID: uuid.UUID(rows[i].ID.Bytes), Email: rows[i].Email}
	}
	return out, nil
}

func (s *secretExpiryStore) ExpireDue(ctx context.Context, limit int) ([]service.ExpiredSecret, error) {
	q := sqlc.New(s.pool)
	if tx, ok := txFromContext(ctx); ok {
		q = sqlc.New(tx)
	}
	rows, err := q.ExpireDueSecrets(ctx, int32(limit)) //nolint:gosec // a constant
	if err != nil {
		return nil, err
	}
	out := make([]service.ExpiredSecret, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.ExpiredSecret{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes),
			Label: r.Label, ExpiresAt: r.ExpiresAt.Time,
		}
	}
	return out, nil
}
