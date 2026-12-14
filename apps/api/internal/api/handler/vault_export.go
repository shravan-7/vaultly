package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// VaultExportService is the consumer-owned port for vault exports (Slice 6.6).
type VaultExportService interface {
	Request(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, format string) (service.VaultExport, error)
	List(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) ([]service.VaultExport, error)
	Link(ctx context.Context, workspaceID, vaultID, exportID, userID uuid.UUID) (service.ExportLink, error)
	OpenLink(ctx context.Context, exportID uuid.UUID, expires, sig string) (service.VaultExport, error)
}

// LocalExportFiles opens stored export files, with local storage.
type LocalExportFiles interface {
	Open(key string) (*os.File, error)
}

// VaultExportHandler serves /vaults/{id}/exports and the local download
// route.
type VaultExportHandler struct {
	exports VaultExportService
	files   LocalExportFiles // nil with S3 storage
	log     *zap.Logger
}

// NewVaultExportHandler returns a VaultExportHandler. files is nil when
// exports live in S3.
func NewVaultExportHandler(exports VaultExportService, files LocalExportFiles, log *zap.Logger) *VaultExportHandler {
	return &VaultExportHandler{exports: exports, files: files, log: log}
}

func toVaultExportResponse(e *service.VaultExport) dto.VaultExportResponse {
	out := dto.VaultExportResponse{
		ID: e.ID.String(), VaultID: e.VaultID.String(), Format: e.Format, Status: e.Status,
		CreatedAt: formatTime(e.CreatedAt), ReadyAt: formatOptTime(e.ReadyAt), ExpiresAt: formatTime(e.ExpiresAt),
	}
	if e.Status == service.ExportReady {
		out.FileName, out.SizeBytes, out.SecretCount = &e.FileName, &e.SizeBytes, &e.SecretCount
	}
	return out
}

func (h *VaultExportHandler) fail(w http.ResponseWriter, err error) {
	response.Error(w, httperr.FromService(err, "Failed to handle the export."))
}

// scope reads the workspace, the vault from the path and the caller.
func (h *VaultExportHandler) scope(w http.ResponseWriter, r *http.Request) (workspaceID, vaultID, userID uuid.UUID, ok bool) {
	ws, ok := workspaceScope(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	vaultID, ok = pathUUID(w, r, "id", "vault")
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Caller missing."))
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return ws.ID, vaultID, userID, true
}

// Create handles POST /vaults/{id}/exports: 202, built by the worker.
// Requires recent re-verification (the route) and the reveal permission.
func (h *VaultExportHandler) Create(w http.ResponseWriter, r *http.Request) {
	ws, vaultID, userID, ok := h.scope(w, r)
	if !ok {
		return
	}
	var req dto.CreateVaultExportRequest
	if !bindJSON(w, r, &req) {
		return
	}
	e, err := h.exports.Request(r.Context(), ws, vaultID, userID, req.Format)
	if err != nil {
		h.fail(w, err)
		return
	}
	response.Success(w, http.StatusAccepted, toVaultExportResponse(&e))
}

// List handles GET /vaults/{id}/exports: the caller's exports of the vault
// from the last 7 days.
func (h *VaultExportHandler) List(w http.ResponseWriter, r *http.Request) {
	ws, vaultID, userID, ok := h.scope(w, r)
	if !ok {
		return
	}
	rows, err := h.exports.List(r.Context(), ws, vaultID, userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]dto.VaultExportResponse, len(rows))
	for i := range rows {
		out[i] = toVaultExportResponse(&rows[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Link handles POST /vaults/{id}/exports/{exportId}/link: a download link
// valid for an hour, for the requester only.
func (h *VaultExportHandler) Link(w http.ResponseWriter, r *http.Request) {
	ws, vaultID, userID, ok := h.scope(w, r)
	if !ok {
		return
	}
	exportID, ok := pathUUID(w, r, "exportId", "export")
	if !ok {
		return
	}
	link, err := h.exports.Link(r.Context(), ws, vaultID, exportID, userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := dto.VaultExportLinkResponse{FileName: link.FileName, ExpiresAt: formatTime(link.ExpiresAt)}
	if link.URL != "" {
		out.URL = &link.URL
	} else {
		out.Path = &link.Path
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, out)
}

// File handles GET /exports/{exportId}/file?expires=&sig=: the file itself,
// for a valid signed link (local storage). No session: the signature is the
// credential, for an hour, like a presigned URL.
func (h *VaultExportHandler) File(w http.ResponseWriter, r *http.Request) {
	exportID, ok := pathUUID(w, r, "exportId", "export")
	if !ok {
		return
	}
	q := r.URL.Query()
	e, err := h.exports.OpenLink(r.Context(), exportID, q.Get("expires"), q.Get("sig"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if h.files == nil {
		h.fail(w, service.ErrExportLinkInvalid)
		return
	}
	f, err := h.files.Open(e.StorageKey)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer f.Close() //nolint:errcheck // read-only
	hdr := w.Header()
	hdr.Set("Content-Type", "application/octet-stream")
	hdr.Set("Content-Disposition", export.ContentDisposition(e.FileName))
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err = io.Copy(w, f); err != nil && !errors.Is(err, context.Canceled) {
		h.log.Warn("export download interrupted", zap.String("export_id", e.ID.String()), zap.Error(err))
	}
}
