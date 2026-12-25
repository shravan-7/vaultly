package handler

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// SecretService is the consumer-owned port for the secret handler (ADR-014).
type SecretService interface {
	Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *service.SecretInput) (service.Secret, error)
	List(ctx context.Context, workspaceID, vaultID uuid.UUID, f *service.SecretFilter, limit, offset int) (service.SecretPage, error)
	Get(ctx context.Context, ref service.SecretRef) (service.Secret, error)
	Reveal(ctx context.Context, ref service.SecretRef, userID uuid.UUID) (service.Secret, service.SecretFields, error)
	RevealField(ctx context.Context, ref service.SecretRef, userID uuid.UUID, field string) (service.Secret, service.SecretFields, error)
	Outline(ctx context.Context, ref service.SecretRef) ([]service.OutlineField, error)
	Update(ctx context.Context, ref service.SecretRef, userID uuid.UUID, in *service.SecretUpdate) (service.Secret, error)
	Trash(ctx context.Context, ref service.SecretRef, userID uuid.UUID) error
	Restore(ctx context.Context, ref service.SecretRef, userID uuid.UUID) (service.Secret, error)
	Extend(ctx context.Context, ref service.SecretRef, userID uuid.UUID, days int) (service.Secret, error)
	Bulk(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *service.SecretBulk) ([]uuid.UUID, error)
	Health(ctx context.Context, workspaceID uuid.UUID) (service.SecretHealthReport, error)
	Find(ctx context.Context, workspaceID, secretID uuid.UUID) (service.Secret, error)
	ExpiringSoon(ctx context.Context, workspaceID uuid.UUID, limit int) ([]service.ExpiringSecretSummary, error)
	Search(ctx context.Context, workspaceID uuid.UUID, f *service.SecretFilter, limit int) (service.SecretSearchPage, error)
	Tags(ctx context.Context, workspaceID uuid.UUID) ([]service.TagCount, error)
}

// SecretHandler serves /vaults/{id}/secrets (Slice 1.4), behind
// RequireWorkspace.
type SecretHandler struct {
	secrets SecretService
	log     *zap.Logger
}

// NewSecretHandler returns a SecretHandler.
func NewSecretHandler(secrets SecretService, log *zap.Logger) *SecretHandler {
	return &SecretHandler{secrets: secrets, log: log}
}

func toSecretResponse(s *service.Secret, fields service.SecretFields) dto.SecretResponse {
	out := dto.SecretResponse{
		ID:                   s.ID.String(),
		VaultID:              s.VaultID.String(),
		WorkspaceID:          s.WorkspaceID.String(),
		Type:                 string(s.Type),
		Label:                s.Label,
		Description:          s.Description,
		Tags:                 s.Tags,
		EnvironmentTag:       string(s.EnvironmentTag),
		Status:               string(s.Status),
		ExpiringSoon:         s.ExpiringSoon(time.Now()),
		CurrentVersionNumber: s.CurrentVersion,
		CreatedBy:            s.CreatedBy.String(),
		CreatedAt:            formatTime(s.CreatedAt),
		UpdatedAt:            formatTime(s.UpdatedAt),
		DeletedAt:            formatOptTime(s.DeletedAt),
		RotateEveryDays:      s.RotateEveryDays,
		RotatedAt:            formatTime(s.RotatedAt),
		RotationDueAt:        formatOptTime(s.RotationDueAt()),
	}
	out.Fields, out.CustomFields = wireFields(fields)
	if s.ExpiresAt != nil {
		at := formatTime(*s.ExpiresAt)
		out.ExpiresAt = &at
	}
	return out
}

// secretTarget resolves the verified workspace and the vault from the path
// and, with withSecret, the secret ({sid}). Without it, ref.SecretID is nil.
func secretTarget(w http.ResponseWriter, r *http.Request, withSecret bool) (service.SecretRef, bool) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return service.SecretRef{}, false
	}
	ref := service.SecretRef{WorkspaceID: scope.ID}
	if ref.VaultID, ok = pathUUID(w, r, "id", "Vault"); !ok {
		return service.SecretRef{}, false
	}
	if withSecret {
		if ref.SecretID, ok = pathUUID(w, r, "sid", "Secret"); !ok {
			return service.SecretRef{}, false
		}
	}
	return ref, true
}

func (h *SecretHandler) fail(w http.ResponseWriter, err error, msg string, secretID uuid.UUID) {
	// Never logs values: the error carries ids only.
	writeServiceError(w, h.log, err, msg, zap.Stringer("secret_id", secretID))
}

// multi reads a filter that takes several values: repeated and/or
// comma-separated, under any of the names.
func multi(q url.Values, names ...string) []string {
	var out []string
	for _, name := range names {
		for _, raw := range q[name] {
			for _, v := range strings.Split(raw, ",") {
				if v = strings.TrimSpace(v); v != "" {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

// defaultKeysetLimit is the page size of a cursor listing without a limit.
const defaultKeysetLimit = 50

// listFilter reads the list query: type, environment (environmentTag,
// environment_tag), status (each repeatable or comma-separated: OR within a
// filter, AND across), tags with tagMatch=all|any, q (or search), and the
// paging: cursor/limit (keyset) or page/perPage (offset, kept for one
// release).
func listFilter(q url.Values) (filter service.SecretFilter, limit int, err error) {
	filter = service.SecretFilter{
		Tags:   multi(q, "tags", "tag"),
		Search: q.Get("q"),
	}
	if filter.Search == "" {
		filter.Search = q.Get("search")
	}
	for _, t := range multi(q, "type") {
		filter.Types = append(filter.Types, service.SecretType(t))
	}
	for _, e := range multi(q, "environment", "environmentTag", "environment_tag") {
		filter.Environments = append(filter.Environments, service.EnvironmentTag(e))
	}
	for _, st := range multi(q, "status") {
		// expiring is not a stored status: active secrets expiring soon.
		if st == "expiring" {
			filter.ExpiringOnly = true
			continue
		}
		filter.Statuses = append(filter.Statuses, service.SecretStatus(st))
	}
	if filter.TagAny, err = service.ParseTagMatch(q.Get("tagMatch")); err != nil {
		return filter, 0, err
	}
	if filter.Sort, err = service.ParseSecretSort(q.Get("sort")); err != nil {
		return filter, 0, err
	}
	filter.Keyset = q.Has("cursor") || q.Has("limit")
	limit = defaultKeysetLimit
	if n, convErr := strconv.Atoi(q.Get("limit")); convErr == nil {
		limit = min(max(n, 1), pagination.MaxPerPage)
	}
	if raw := q.Get("cursor"); raw != "" {
		c, decodeErr := service.DecodeSecretCursor(raw, filter.Sort)
		if decodeErr != nil {
			return filter, 0, decodeErr
		}
		filter.After = &c
	}
	return filter, limit, nil
}

func toSecretResponses(secrets []service.Secret) []dto.SecretResponse {
	out := make([]dto.SecretResponse, len(secrets))
	for i := range secrets {
		out[i] = toSecretResponse(&secrets[i], nil)
	}
	return out
}

// List handles GET /vaults/{id}/secrets: metadata only, never values.
func (h *SecretHandler) List(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, false)
	if !ok {
		return
	}
	filter, limit, err := listFilter(r.URL.Query())
	if err != nil {
		h.fail(w, err, "Failed to list secrets.", uuid.Nil)
		return
	}
	if filter.Keyset {
		page, listErr := h.secrets.List(r.Context(), ref.WorkspaceID, ref.VaultID, &filter, limit, 0)
		if listErr != nil {
			h.fail(w, listErr, "Failed to list secrets.", uuid.Nil)
			return
		}
		response.SuccessWithMeta(w, http.StatusOK, toSecretResponses(page.Secrets), dto.CursorMeta{
			NextCursor: page.NextCursor, HasMore: page.NextCursor != "", Limit: limit,
		})
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	page, err := h.secrets.List(r.Context(), ref.WorkspaceID, ref.VaultID, &filter, p.PerPage, p.Offset())
	if err != nil {
		h.fail(w, err, "Failed to list secrets.", uuid.Nil)
		return
	}
	response.SuccessWithMeta(w, http.StatusOK, toSecretResponses(page.Secrets), pagination.NewMeta(p, page.Total))
}

// Search handles GET /secrets/search: the same filters, ranking and cursor
// as a vault's list, across every vault the caller can open, or the ones
// asked for (vaultId), or only their favorites (favorites=true).
func (h *SecretHandler) Search(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	filter, limit, err := listFilter(r.URL.Query())
	if err != nil {
		h.fail(w, err, "Failed to search secrets.", uuid.Nil)
		return
	}
	for _, raw := range multi(r.URL.Query(), "vaultId") {
		id, parseErr := uuid.Parse(raw)
		if parseErr != nil {
			response.Error(w, apperrors.ValidationError("vaultId must be a vault's id.", "vaultId"))
			return
		}
		filter.VaultIDs = append(filter.VaultIDs, id)
	}
	filter.FavoritesOnly = r.URL.Query().Get("favorites") == "true"
	if raw := r.URL.Query().Get("expiringDays"); raw != "" {
		days, convErr := strconv.Atoi(raw)
		if convErr != nil || days < 1 || days > service.SecretExpiringDaysMax {
			response.Error(w, apperrors.ValidationError("expiringDays must be 1 to 366.", "expiringDays"))
			return
		}
		filter.ExpiringOnly, filter.ExpiringDays = true, days
	}
	page, err := h.secrets.Search(r.Context(), scope.ID, &filter, limit)
	if err != nil {
		h.fail(w, err, "Failed to search secrets.", uuid.Nil)
		return
	}
	out := make([]dto.SecretSearchResponse, len(page.Results))
	for i := range page.Results {
		out[i] = dto.SecretSearchResponse{
			SecretResponse: toSecretResponse(&page.Results[i].Secret, nil), VaultName: page.Results[i].VaultName,
		}
	}
	response.SuccessWithMeta(w, http.StatusOK, out, dto.CursorMeta{
		NextCursor: page.NextCursor, HasMore: page.NextCursor != "", Limit: limit,
	})
}

// Create handles POST /vaults/{id}/secrets. The response is metadata only.
func (h *SecretHandler) Create(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, false)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.CreateSecretRequest
	if !bindJSON(w, r, &req) {
		return
	}
	sec, err := h.secrets.Create(r.Context(), ref.WorkspaceID, ref.VaultID, userID, &service.SecretInput{
		Type: service.SecretType(req.Type), Label: req.Label, Description: req.Description, Tags: req.Tags,
		EnvironmentTag: service.EnvironmentTag(req.EnvironmentTag), ExpiresAt: req.ExpiresAt, RotateEveryDays: req.RotateEveryDays, Fields: req.Fields,
		CustomFields: serviceCustomFields(req.CustomFields),
	})
	if err != nil {
		h.fail(w, err, "Failed to create secret.", uuid.Nil)
		return
	}
	response.Success(w, http.StatusCreated, toSecretResponse(&sec, nil))
}

// Get handles GET /vaults/{id}/secrets/{sid}[?reveal=true]. Only reveal=true
// decrypts; that response must never be cached.
func (h *SecretHandler) Get(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	// ?field reveals one field (ADR-065), here only: shares and versions
	// take ?reveal=true alone. An empty ?field= names no field, so it's a
	// 404, never the whole secret.
	_, oneField := r.URL.Query()["field"]
	if wantsReveal(r) || oneField {
		userID, ok := currentUser(w, r)
		if !ok {
			return
		}
		var (
			sec    service.Secret
			fields service.SecretFields
			err    error
		)
		if oneField {
			sec, fields, err = h.secrets.RevealField(r.Context(), ref, userID, r.URL.Query().Get("field"))
		} else {
			sec, fields, err = h.secrets.Reveal(r.Context(), ref, userID)
		}
		if err != nil {
			h.fail(w, err, "Failed to reveal secret.", ref.SecretID)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		out := toSecretResponse(&sec, fields)
		if oneField {
			// The one field asked for is in fields, custom or not; an empty
			// list here would claim the secret has no custom fields.
			out.CustomFields = nil
		}
		response.Success(w, http.StatusOK, out)
		return
	}
	sec, err := h.secrets.Get(r.Context(), ref)
	if err != nil {
		h.fail(w, err, "Failed to load secret.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, toSecretResponse(&sec, nil))
}

// Outline handles GET /vaults/{id}/secrets/{sid}/outline: which fields are
// filled in, and the values of those that aren't secret (ADR-103).
func (h *SecretHandler) Outline(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	fields, err := h.secrets.Outline(r.Context(), ref)
	if err != nil {
		h.fail(w, err, "Failed to load the secret's fields.", ref.SecretID)
		return
	}
	out := make([]dto.OutlineField, len(fields))
	for i := range fields {
		f := &fields[i]
		out[i] = dto.OutlineField{Name: f.Name, Custom: f.Custom, Value: f.Value}
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, out)
}

// updateProblem is what's wrong with a change as a whole, or nil.
func updateProblem(req *dto.UpdateSecretRequest) *apperrors.AppError {
	if req.Empty() {
		return apperrors.ValidationError("Provide at least one field to change.", "")
	}
	if len(req.SetFields) > 0 && (req.Fields != nil || req.CustomFields != nil) {
		return apperrors.ValidationError("setFields can't go with fields or customFields, which replace them all.", "setFields")
	}
	return nil
}

// Update handles PATCH /vaults/{id}/secrets/{sid}.
func (h *SecretHandler) Update(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.UpdateSecretRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if problem := updateProblem(&req); problem != nil {
		response.Error(w, problem)
		return
	}
	in := &service.SecretUpdate{
		Label: req.Label, Description: req.Description, EnvironmentTag: (*service.EnvironmentTag)(req.EnvironmentTag),
		SetExpiresAt: req.ExpiresAt.Set, ExpiresAt: req.ExpiresAt.Value,
		SetRotateEvery: req.RotateEveryDays.Set, RotateEveryDays: req.RotateEveryDays.Value,
		Fields: req.Fields, SetFields: req.SetFields,
	}
	if req.CustomFields != nil {
		custom := serviceCustomFields(*req.CustomFields)
		if custom == nil {
			custom = []service.CustomField{} // `[]` removes them all
		}
		in.CustomFields = &custom
	}
	if req.Tags != nil {
		in.TagsSet, in.Tags = true, *req.Tags
	}
	sec, err := h.secrets.Update(r.Context(), ref, userID, in)
	if err != nil {
		h.fail(w, err, "Failed to update secret.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, toSecretResponse(&sec, nil))
}

// Delete handles DELETE /vaults/{id}/secrets/{sid}: move to trash.
func (h *SecretHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	if err := h.secrets.Trash(r.Context(), ref, userID); err != nil {
		h.fail(w, err, "Failed to delete secret.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Secret moved to trash."})
}

// Restore handles POST /vaults/{id}/secrets/{sid}/restore: out of the trash.
func (h *SecretHandler) Restore(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	sec, err := h.secrets.Restore(r.Context(), ref, userID)
	if err != nil {
		h.fail(w, err, "Failed to restore secret.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, toSecretResponse(&sec, nil))
}

// Tags handles GET /tags: the workspace's tags in use, for autocomplete.
func (h *SecretHandler) Tags(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	tags, err := h.secrets.Tags(r.Context(), scope.ID)
	if err != nil {
		h.fail(w, err, "Failed to list tags.", uuid.Nil)
		return
	}
	out := make([]dto.TagResponse, len(tags))
	for i, t := range tags {
		out[i] = dto.TagResponse{Tag: t.Tag, SecretCount: t.Count}
	}
	response.Success(w, http.StatusOK, out)
}

// queryTrue is how a query parameter turns something on.
const queryTrue = "true"

// wantsReveal reports ?reveal=true: the only way values leave the server.
func wantsReveal(r *http.Request) bool {
	q := r.URL.Query()
	return q.Get("reveal") == queryTrue
}

// Extend handles POST /vaults/{id}/secrets/{sid}/extend: the expiry moves
// forward by 30, 90 or 365 days, from now or the current expiry, whichever is
// later (Slice 5.3).
func (h *SecretHandler) Extend(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.ExtendSecretRequest
	if !bindJSON(w, r, &req) {
		return
	}
	sec, err := h.secrets.Extend(r.Context(), ref, userID, req.Days)
	if err != nil {
		h.fail(w, err, "Failed to extend the secret's expiry.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, toSecretResponse(&sec, nil))
}

// Bulk handles POST /vaults/{id}/secrets/bulk: one change to several secrets,
// all of them or none (ADR-088).
func (h *SecretHandler) Bulk(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, false)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.BulkSecretsRequest
	if !bindJSON(w, r, &req) {
		return
	}
	in := service.SecretBulk{
		Action: service.SecretBulkAction(req.Action), SecretIDs: make([]uuid.UUID, len(req.SecretIDs)),
		AddTags: req.AddTags, RemoveTags: req.RemoveTags, Days: req.Days,
	}
	for i, id := range req.SecretIDs {
		in.SecretIDs[i] = uuid.MustParse(id) // validated
	}
	if req.ToVaultID != "" {
		in.ToVaultID = uuid.MustParse(req.ToVaultID)
	}
	ids, err := h.secrets.Bulk(r.Context(), ref.WorkspaceID, ref.VaultID, userID, &in)
	if err != nil {
		h.fail(w, err, "Failed to change the secrets.", uuid.Nil)
		return
	}
	out := dto.BulkSecretsResponse{SecretIDs: make([]string, len(ids))}
	for i, id := range ids {
		out.SecretIDs[i] = id.String()
	}
	response.Success(w, http.StatusOK, out)
}

// Find handles GET /secrets/{sid}: a secret's metadata wherever it is now,
// for a link from before it was moved.
func (h *SecretHandler) Find(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "sid", "Secret")
	if !ok {
		return
	}
	sec, err := h.secrets.Find(r.Context(), scope.ID, id)
	if err != nil {
		h.fail(w, err, "Failed to find the secret.", id)
		return
	}
	response.Success(w, http.StatusOK, toSecretResponse(&sec, nil))
}

// Health handles GET /secrets/health: the secrets whose values are overdue,
// old, weak or used twice (ADR-089).
func (h *SecretHandler) Health(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	report, err := h.secrets.Health(r.Context(), scope.ID)
	if err != nil {
		h.fail(w, err, "Failed to check the secrets.", uuid.Nil)
		return
	}
	out := make([]dto.SecretHealthResponse, len(report.Secrets))
	for i := range report.Secrets {
		s := &report.Secrets[i]
		out[i] = dto.SecretHealthResponse{
			SecretSearchResponse: dto.SecretSearchResponse{SecretResponse: toSecretResponse(&s.Secret, nil), VaultName: s.VaultName},
			Overdue:              s.Overdue, Old: s.Old, Weak: s.Weak, ReusedIn: make([]string, len(s.ReusedIn)), ReusedCount: s.ReusedCount,
		}
		for j, id := range s.ReusedIn {
			out[i].ReusedIn[j] = id.String()
		}
	}
	response.SuccessWithMeta(w, http.StatusOK, out, dto.SecretHealthMeta{Checked: report.Checked, Total: report.Total})
}

// Expiring handles GET /secrets/expiring: the next secrets to expire across
// the vaults the caller can open (the dashboard's card).
func (h *SecretHandler) Expiring(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	limit := 5
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		limit = n
	}
	rows, err := h.secrets.ExpiringSoon(r.Context(), scope.ID, limit)
	if err != nil {
		h.fail(w, err, "Failed to list expiring secrets.", uuid.Nil)
		return
	}
	out := make([]dto.ExpiringSecretResponse, len(rows))
	for i := range rows {
		out[i] = dto.ExpiringSecretResponse{
			ID: rows[i].ID.String(), VaultID: rows[i].VaultID.String(), VaultName: rows[i].VaultName,
			Type: string(rows[i].Type), Label: rows[i].Label, ExpiresAt: formatTime(rows[i].ExpiresAt),
		}
	}
	response.Success(w, http.StatusOK, out)
}
