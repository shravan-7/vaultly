package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// SecretVersionService is the consumer-owned port for version history
// (Slice 1.5). *service.SecretService satisfies it.
type SecretVersionService interface {
	ListVersions(ctx context.Context, ref service.SecretRef) ([]service.SecretVersionView, error)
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
	return dto.SecretVersionResponse{
		ID:             v.ID.String(),
		SecretID:       v.SecretID.String(),
		VersionNumber:  v.Number,
		VersionLabel:   v.Label,
		IsCurrent:      v.IsCurrent,
		Fields:         fields,
		CreatedBy:      v.CreatedBy.String(),
		CreatedByEmail: v.CreatedByEmail,
		CreatedAt:      formatTime(v.CreatedAt),
	}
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
	versions, err := h.versions.ListVersions(r.Context(), ref)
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
