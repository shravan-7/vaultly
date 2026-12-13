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
	Update(ctx context.Context, ref service.SecretRef, userID uuid.UUID, in *service.SecretUpdate) (service.Secret, error)
	Trash(ctx context.Context, ref service.SecretRef, userID uuid.UUID) error
	Restore(ctx context.Context, ref service.SecretRef, userID uuid.UUID) (service.Secret, error)
	Extend(ctx context.Context, ref service.SecretRef, userID uuid.UUID, days int) (service.Secret, error)
	ExpiringSoon(ctx context.Context, workspaceID uuid.UUID, limit int) ([]service.ExpiringSecretSummary, error)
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
		Fields:               fields,
		CreatedBy:            s.CreatedBy.String(),
		CreatedAt:            formatTime(s.CreatedAt),
		UpdatedAt:            formatTime(s.UpdatedAt),
	}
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

// listFilter reads the list query: type, environmentTag (or
// environment_tag), status, tags (comma-separated and/or repeated), search.
func listFilter(q url.Values) service.SecretFilter {
	env := q.Get("environmentTag")
	if env == "" {
		env = q.Get("environment_tag")
	}
	var tags []string
	for _, raw := range q["tags"] {
		for _, t := range strings.Split(raw, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
	}
	filter := service.SecretFilter{
		Type:           service.SecretType(q.Get("type")),
		EnvironmentTag: service.EnvironmentTag(env),
		Status:         service.SecretStatus(q.Get("status")),
		Tags:           tags,
		Search:         q.Get("search"),
	}
	// status=expiring is not a stored status: active secrets expiring soon.
	if q.Get("status") == "expiring" {
		filter.Status, filter.ExpiringOnly = "", true
	}
	return filter
}

// List handles GET /vaults/{id}/secrets: metadata only, never values.
func (h *SecretHandler) List(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, false)
	if !ok {
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	filter := listFilter(r.URL.Query())
	page, err := h.secrets.List(r.Context(), ref.WorkspaceID, ref.VaultID, &filter, p.PerPage, p.Offset())
	if err != nil {
		h.fail(w, err, "Failed to list secrets.", uuid.Nil)
		return
	}
	out := make([]dto.SecretResponse, len(page.Secrets))
	for i := range page.Secrets {
		out[i] = toSecretResponse(&page.Secrets[i], nil)
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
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
		EnvironmentTag: service.EnvironmentTag(req.EnvironmentTag), ExpiresAt: req.ExpiresAt, Fields: req.Fields,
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
	if wantsReveal(r) {
		userID, ok := currentUser(w, r)
		if !ok {
			return
		}
		sec, fields, err := h.secrets.Reveal(r.Context(), ref, userID)
		if err != nil {
			h.fail(w, err, "Failed to reveal secret.", ref.SecretID)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		response.Success(w, http.StatusOK, toSecretResponse(&sec, fields))
		return
	}
	sec, err := h.secrets.Get(r.Context(), ref)
	if err != nil {
		h.fail(w, err, "Failed to load secret.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, toSecretResponse(&sec, nil))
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
	if req.Empty() {
		response.Error(w, apperrors.ValidationError("Provide at least one field to change.", ""))
		return
	}
	in := &service.SecretUpdate{
		Label: req.Label, Description: req.Description, EnvironmentTag: (*service.EnvironmentTag)(req.EnvironmentTag),
		SetExpiresAt: req.ExpiresAt.Set, ExpiresAt: req.ExpiresAt.Value, Fields: req.Fields,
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

// wantsReveal reports ?reveal=true: the only way values leave the server.
func wantsReveal(r *http.Request) bool {
	return r.URL.Query().Get("reveal") == "true"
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
