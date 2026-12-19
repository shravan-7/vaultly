package handler

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// SecretVersionService is the consumer-owned port for version history
// (Slice 1.5). *service.SecretService satisfies it.
type SecretVersionService interface {
	ListVersions(ctx context.Context, ref service.SecretRef, f *service.SecretVersionFilter) ([]service.SecretVersionView, error)
	CompareVersions(ctx context.Context, ref service.SecretRef, fromID, toID, userID uuid.UUID, reveal bool) (service.VersionComparison, error)
	PreviewRestore(ctx context.Context, ref service.SecretRef, versionID uuid.UUID) (service.RestorePreview, error)
	GetVersion(ctx context.Context, ref service.SecretRef, versionID, userID uuid.UUID, reveal bool) (service.SecretVersionView, service.SecretFields, error)
	RestoreVersion(ctx context.Context, ref service.SecretRef, versionID, userID uuid.UUID) (service.Secret, error)
	SetVersionLabel(ctx context.Context, ref service.SecretRef, versionID, userID uuid.UUID, label string) (service.SecretVersionView, error)
}

// SecretVersionHandler serves /vaults/{id}/secrets/{sid}/versions.
type SecretVersionHandler struct {
	versions SecretVersionService
	errs     *SecretHandler // shares the 5xx logging
}

// NewSecretVersionHandler returns a SecretVersionHandler. secrets supplies
// the shared error logging.
func NewSecretVersionHandler(versions SecretVersionService, secrets *SecretHandler) *SecretVersionHandler {
	return &SecretVersionHandler{versions: versions, errs: secrets}
}

func toVersionResponse(v *service.SecretVersionView, fields service.SecretFields) dto.SecretVersionResponse {
	out := dto.SecretVersionResponse{
		ID:             v.ID.String(),
		SecretID:       v.SecretID.String(),
		VersionNumber:  v.Number,
		VersionLabel:   v.Label,
		IsCurrent:      v.IsCurrent,
		CreatedBy:      v.CreatedBy.String(),
		CreatedByEmail: v.CreatedByEmail,
		CreatedAt:      formatTime(v.CreatedAt),
	}
	out.Fields, out.CustomFields = wireFields(fields)
	if v.RestoredFromID != nil {
		id := v.RestoredFromID.String()
		out.RestoredFromVersionID, out.RestoredFromVersionNumber = &id, v.RestoredFromNumber
	}
	return out
}

// versionFilter reads ?q= (a label), and from= and to= (an RFC 3339 time or a
// date; a date to= covers that whole day).
func versionFilter(q url.Values) (service.SecretVersionFilter, error) {
	f := service.SecretVersionFilter{Q: q.Get("q")}
	bounds := []struct {
		name string
		dst  **time.Time
		end  bool
	}{{"from", &f.From, false}, {"to", &f.To, true}}
	for i := range bounds {
		p := &bounds[i]
		raw := q.Get(p.name)
		if raw == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			day, dayErr := time.Parse(time.DateOnly, raw)
			if dayErr != nil {
				return f, service.InvalidFieldError(p.name, "must be a date or an RFC 3339 time")
			}
			t = day
			if p.end {
				t = day.Add(24*time.Hour - time.Nanosecond)
			}
		}
		*p.dst = &t
	}
	return f, nil
}

func versionTarget(w http.ResponseWriter, r *http.Request) (ref service.SecretRef, version uuid.UUID, ok bool) {
	if ref, ok = secretTarget(w, r, true); !ok {
		return service.SecretRef{}, uuid.Nil, false
	}
	version, ok = pathUUID(w, r, "vid", "Version")
	return ref, version, ok
}

// List handles GET …/versions: the history, newest first, no values.
func (h *SecretVersionHandler) List(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	filter, err := versionFilter(r.URL.Query())
	if err != nil {
		h.errs.fail(w, err, "Failed to list versions.", ref.SecretID)
		return
	}
	versions, err := h.versions.ListVersions(r.Context(), ref, &filter)
	if err != nil {
		h.errs.fail(w, err, "Failed to list versions.", ref.SecretID)
		return
	}
	out := make([]dto.SecretVersionResponse, len(versions))
	for i := range versions {
		out[i] = toVersionResponse(&versions[i], nil)
	}
	response.Success(w, http.StatusOK, out)
}

// Get handles GET …/versions/{vid}[?reveal=true]: view an old version's
// values without restoring it.
func (h *SecretVersionHandler) Get(w http.ResponseWriter, r *http.Request) {
	ref, version, ok := versionTarget(w, r)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	reveal := wantsReveal(r)
	v, fields, err := h.versions.GetVersion(r.Context(), ref, version, userID, reveal)
	if err != nil {
		h.errs.fail(w, err, "Failed to load version.", ref.SecretID)
		return
	}
	if reveal {
		w.Header().Set("Cache-Control", "no-store")
	}
	response.Success(w, http.StatusOK, toVersionResponse(&v, fields))
}

// Restore handles POST …/versions/{vid}/restore: the old values become a new
// current version (copy-on-restore).
func (h *SecretVersionHandler) Restore(w http.ResponseWriter, r *http.Request) {
	ref, version, ok := versionTarget(w, r)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	sec, err := h.versions.RestoreVersion(r.Context(), ref, version, userID)
	if err != nil {
		h.errs.fail(w, err, "Failed to restore version.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusCreated, dto.RestoreVersionResponse{
		Message:          "Version restored as new current version.",
		NewVersionNumber: sec.CurrentVersion,
		Secret:           toSecretResponse(&sec, nil),
	})
}

// SetLabel handles PATCH …/versions/{vid}/label.
func (h *SecretVersionHandler) SetLabel(w http.ResponseWriter, r *http.Request) {
	ref, version, ok := versionTarget(w, r)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.SetVersionLabelRequest
	if !bindJSON(w, r, &req) {
		return
	}
	v, err := h.versions.SetVersionLabel(r.Context(), ref, version, userID, req.VersionLabel)
	if err != nil {
		h.errs.fail(w, err, "Failed to label version.", ref.SecretID)
		return
	}
	response.Success(w, http.StatusOK, toVersionResponse(&v, nil))
}

// Compare handles GET …/versions/compare?from=&to=[&reveal=true]: the two
// versions field by field. It needs reveal_secrets, and holds no values
// unless reveal=true.
func (h *SecretVersionHandler) Compare(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	from, fromErr := uuid.Parse(q.Get("from"))
	to, toErr := uuid.Parse(q.Get("to"))
	if fromErr != nil || toErr != nil {
		h.errs.fail(w, service.InvalidFieldError("from", "from and to must be version ids"), "Failed to compare versions.", ref.SecretID)
		return
	}
	reveal := wantsReveal(r)
	cmp, err := h.versions.CompareVersions(r.Context(), ref, from, to, userID, reveal)
	if err != nil {
		h.errs.fail(w, err, "Failed to compare versions.", ref.SecretID)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	out := dto.VersionComparisonResponse{
		From: toVersionResponse(&cmp.From, nil), To: toVersionResponse(&cmp.To, nil), Revealed: cmp.Revealed,
		Fields: make([]dto.FieldDiffResponse, len(cmp.Fields)),
	}
	for i := range cmp.Fields {
		f := &cmp.Fields[i]
		out.Fields[i] = dto.FieldDiffResponse{
			Name: f.Name, Status: string(f.Status), From: f.From, To: f.To, Custom: f.Custom, Hidden: f.Hidden,
		}
	}
	response.Success(w, http.StatusOK, out)
}

// RestorePreview handles GET …/versions/{vid}/restore-preview: which fields a
// restore would change, by name only.
func (h *SecretVersionHandler) RestorePreview(w http.ResponseWriter, r *http.Request) {
	ref, version, ok := versionTarget(w, r)
	if !ok {
		return
	}
	preview, err := h.versions.PreviewRestore(r.Context(), ref, version)
	if err != nil {
		h.errs.fail(w, err, "Failed to preview the restore.", ref.SecretID)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	out := dto.RestorePreviewResponse{
		Source: toVersionResponse(&preview.Source, nil), Current: toVersionResponse(&preview.Current, nil),
		Changes: make([]dto.RestoreChangeResponse, len(preview.Changes)),
	}
	for i := range preview.Changes {
		c := &preview.Changes[i]
		out.Changes[i] = dto.RestoreChangeResponse{Name: c.Name, Status: string(c.Status), Custom: c.Custom}
	}
	response.Success(w, http.StatusOK, out)
}
