package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// HeaderShareToken carries a share link's token, out of the URL.
const HeaderShareToken = "X-Share-Token"

// HeaderShareUnlock carries the unlock token from POST /share/{token}/unlock.
const HeaderShareUnlock = "X-Share-Unlock"

// ShareService is the consumer-owned port for share links (Slice 1.8).
type ShareService interface {
	Create(ctx context.Context, ref service.SecretRef, userID uuid.UUID, in *service.ShareInput) (service.CreatedShareLink, error)
	List(ctx context.Context, workspaceID uuid.UUID, secretID *uuid.UUID, status service.ShareStatusFilter, search string, limit, offset int) (service.ShareLinkPage, error)
	Detail(ctx context.Context, workspaceID, id uuid.UUID) (service.ShareLinkDetail, error)
	Views(ctx context.Context, workspaceID, id uuid.UUID, cursor string, limit int) (service.ShareViewPage, error)
	Revoke(ctx context.Context, workspaceID, id uuid.UUID) error
	Inspect(ctx context.Context, token string) (service.ShareLink, error)
	Unlock(ctx context.Context, token, password string) (string, error)
	Reveal(ctx context.Context, token, unlockToken string) (service.ShareLink, service.SecretFields, error)
}

// ShareHandler serves share links: management (authenticated, workspace-
// scoped) and the public recipient endpoints.
type ShareHandler struct {
	shares ShareService
	log    *zap.Logger
}

// NewShareHandler returns a ShareHandler.
func NewShareHandler(shares ShareService, log *zap.Logger) *ShareHandler {
	return &ShareHandler{shares: shares, log: log}
}

func (h *ShareHandler) fail(w http.ResponseWriter, err error, msg string) {
	writeServiceError(w, h.log, err, msg)
}

func toShareLinkResponse(l *service.ShareLink) dto.ShareLinkResponse {
	out := dto.ShareLinkResponse{
		ID:                l.ID.String(),
		SecretID:          l.SecretID.String(),
		VaultID:           l.VaultID.String(),
		SecretLabel:       l.SecretLabel,
		VersionNumber:     l.VersionNumber,
		PasswordProtected: l.PasswordProtected(),
		MaxViews:          l.MaxViews,
		ViewCount:         l.ViewCount,
		State:             string(l.State(time.Now())),
		ExpiresAt:         formatTime(l.ExpiresAt),
		CreatedBy:         l.CreatedBy.String(),
		CreatorName:       l.CreatorName,
		CreatorEmail:      l.CreatorEmail,
		CreatedAt:         formatTime(l.CreatedAt),
		NotifyOnView:      l.NotifyOnView,
		Recipient:         l.Recipient,
	}
	if l.RevokedAt != nil {
		at := formatTime(*l.RevokedAt)
		out.RevokedAt = &at
	}
	if l.LastViewedAt != nil {
		at := formatTime(*l.LastViewedAt)
		out.LastViewedAt = &at
	}
	return out
}

func toShareViewResponses(views []service.ShareView) []dto.ShareViewResponse {
	out := make([]dto.ShareViewResponse, len(views))
	for i := range views {
		v := &views[i]
		out[i] = dto.ShareViewResponse{
			ID: v.ID.String(), ViewedAt: formatTime(v.ViewedAt), IP: v.IP, Browser: v.Browser(), UserAgent: v.UserAgent,
		}
	}
	return out
}

// Create handles POST /vaults/{id}/secrets/{sid}/share.
func (h *ShareHandler) Create(w http.ResponseWriter, r *http.Request) {
	ref, ok := secretTarget(w, r, true)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.CreateShareLinkRequest
	if !bindJSON(w, r, &req) {
		return
	}
	in := &service.ShareInput{
		TTL: req.TTL, ExpiresAt: req.ExpiresAt, MaxViews: req.MaxViews, Password: req.Password,
		NotifyOnView: req.NotifyOnView, Recipient: req.Recipient,
	}
	if req.VersionID != nil {
		id, parseErr := uuid.Parse(*req.VersionID)
		if parseErr != nil {
			h.fail(w, service.ErrSecretVersionNotFound, "Failed to create share link.")
			return
		}
		in.VersionID = &id
	}
	created, err := h.shares.Create(r.Context(), ref, userID, in)
	if err != nil {
		h.fail(w, err, "Failed to create share link.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusCreated, dto.CreatedShareLinkResponse{
		ShareLinkResponse: toShareLinkResponse(&created.Link),
		Token:             created.Token,
		Path:              "/share#" + created.Token,
	})
}

// List handles GET /share-links?secretId=&status=active|expired|revoked|exhausted|locked|all&page=&perPage=.
// Without status, only active links are listed.
func (h *ShareHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	var secretID *uuid.UUID
	if raw := q.Get("secretId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			// No secret has a malformed id: an empty page, still with meta.
			response.SuccessWithMeta(w, http.StatusOK, []dto.ShareLinkResponse{}, pagination.NewMeta(pagination.FromQuery(q), 0))
			return
		}
		secretID = &id
	}
	status, err := service.ParseShareStatus(q.Get("status"))
	if err != nil {
		h.fail(w, err, "Failed to list share links.")
		return
	}
	p := pagination.FromQuery(q)
	page, err := h.shares.List(r.Context(), scope.ID, secretID, status, q.Get("search"), p.PerPage, p.Offset())
	if err != nil {
		h.fail(w, err, "Failed to list share links.")
		return
	}
	out := make([]dto.ShareLinkResponse, len(page.Links))
	for i := range page.Links {
		out[i] = toShareLinkResponse(&page.Links[i])
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

// Detail handles GET /share-links/{id}: the link and its newest views.
func (h *ShareHandler) Detail(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Share link")
	if !ok {
		return
	}
	detail, err := h.shares.Detail(r.Context(), scope.ID, id)
	if err != nil {
		h.fail(w, err, "Failed to load share link.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, dto.ShareLinkDetailResponse{
		ShareLinkResponse: toShareLinkResponse(&detail.Link),
		Views:             toShareViewResponses(detail.Views.Views),
		NextCursor:        detail.Views.NextCursor,
	})
}

// Views handles GET /share-links/{id}/views?cursor=: older views.
func (h *ShareHandler) Views(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Share link")
	if !ok {
		return
	}
	page, err := h.shares.Views(r.Context(), scope.ID, id, r.URL.Query().Get("cursor"), service.ShareViewsPageSize)
	if err != nil {
		h.fail(w, err, "Failed to load views.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, map[string]any{
		"views": toShareViewResponses(page.Views), "nextCursor": page.NextCursor,
	})
}

// Revoke handles DELETE /share-links/{id}.
func (h *ShareHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Share link")
	if !ok {
		return
	}
	if err := h.shares.Revoke(r.Context(), scope.ID, id); err != nil {
		h.fail(w, err, "Failed to revoke share link.")
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Share link revoked."})
}

// publicHeaders: share responses are never cached, and the page's URL (which
// holds the token) is never sent onward as a referrer.
func publicHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func toPublicShare(l *service.ShareLink, fields service.SecretFields) dto.PublicShareResponse {
	out := dto.PublicShareResponse{
		PasswordProtected: l.PasswordProtected(),
		ExpiresAt:         formatTime(l.ExpiresAt),
	}
	out.Fields, out.CustomFields = wireFields(fields)
	if l.SecretType != "" {
		secretType := string(l.SecretType)
		out.SecretType, out.SecretLabel = &secretType, &l.SecretLabel
		out.SharedBy, out.WorkspaceName = &l.SharerName, &l.WorkspaceName
	}
	if l.MaxViews != nil {
		left := max(*l.MaxViews-l.ViewCount, 0)
		out.ViewsRemaining = &left
	}
	return out
}

// shareToken is the link's token: in X-Share-Token, or in the path as older
// clients send it.
func shareToken(r *http.Request) string {
	if token := chi.URLParam(r, "token"); token != "" {
		return token
	}
	return r.Header.Get(HeaderShareToken)
}

// Get handles the public GET /share[?reveal=true] and GET /share/{token}. Without reveal it
// spends nothing; with it, it spends one view (and, for a protected link,
// needs the X-Share-Unlock token).
func (h *ShareHandler) Get(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w)
	token := shareToken(r)
	if wantsReveal(r) {
		link, fields, err := h.shares.Reveal(r.Context(), token, r.Header.Get(HeaderShareUnlock))
		if err != nil {
			h.fail(w, err, "Failed to open share link.")
			return
		}
		response.Success(w, http.StatusOK, toPublicShare(&link, fields))
		return
	}
	link, err := h.shares.Inspect(r.Context(), token)
	if err != nil {
		h.fail(w, err, "Failed to open share link.")
		return
	}
	response.Success(w, http.StatusOK, toPublicShare(&link, nil))
}

// Unlock handles the public POST /share/unlock and /share/{token}/unlock.
func (h *ShareHandler) Unlock(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w)
	var req dto.UnlockShareRequest
	if !bindJSON(w, r, &req) {
		return
	}
	unlock, err := h.shares.Unlock(r.Context(), shareToken(r), req.Password)
	if err != nil {
		h.fail(w, err, "Failed to unlock share link.")
		return
	}
	response.Success(w, http.StatusOK, dto.UnlockShareResponse{
		UnlockToken: unlock, ExpiresInSeconds: int(service.ShareUnlockTTL.Seconds()),
	})
}
