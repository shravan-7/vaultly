package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// Access review (Slice 3.4): /vault-access, /vault-access/mine and
// /vault-access/export.

// maxExpiringDays bounds the expiring filter; grants last at most a year.
const maxExpiringDays = 366

func toGrantOverviewResponse(g *service.GrantOverview) dto.GrantOverviewResponse {
	out := dto.GrantOverviewResponse{
		VaultGrantResponse: toVaultGrantResponse(&g.VaultGrantView),
		VaultID:            g.VaultID.String(),
		VaultName:          g.VaultName,
	}
	if g.AccessRequestID != nil {
		id := g.AccessRequestID.String()
		out.AccessRequestID = &id
	}
	return out
}

// grantFilter parses ?vaultId=&userId=&expiring=7d&sort=person; writes a 400 on a
// malformed value.
func grantFilter(w http.ResponseWriter, q url.Values) (*service.GrantFilter, bool) {
	f := &service.GrantFilter{}
	for name, dst := range map[string]**uuid.UUID{"vaultId": &f.VaultID, "userId": &f.UserID} {
		if raw := q.Get(name); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				response.Error(w, apperrors.ValidationError(name+" must be a UUID.", name))
				return nil, false
			}
			*dst = &id
		}
	}
	if raw := q.Get("expiring"); raw != "" {
		days, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil || !strings.HasSuffix(raw, "d") || days < 1 || days > maxExpiringDays {
			response.Error(w, apperrors.ValidationError("expiring must be a number of days, like 7d.", "expiring"))
			return nil, false
		}
		before := time.Now().Add(time.Duration(days) * 24 * time.Hour)
		f.ExpiringBefore = &before
	}
	switch q.Get("sort") {
	case "", "vault":
	case "person":
		f.ByPerson = true
	default:
		response.Error(w, apperrors.ValidationError("sort must be vault or person.", "sort"))
		return nil, false
	}
	return f, true
}

// Overview handles GET /vault-access: the workspace's live grants, and who
// opens every vault by role.
func (h *VaultAccessHandler) Overview(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f, ok := grantFilter(w, q)
	if !ok {
		return
	}
	p := pagination.FromQuery(q)
	page, err := h.access.Overview(r.Context(), scope.ID, f, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list vault access."))
		return
	}
	out := dto.VaultAccessOverviewResponse{
		FullAccess: make([]dto.MemberResponse, len(page.FullAccess)),
		Grants:     make([]dto.GrantOverviewResponse, len(page.Grants)),
	}
	for i := range page.FullAccess {
		out.FullAccess[i] = toMemberResponse(&page.FullAccess[i])
	}
	for i := range page.Grants {
		out.Grants[i] = toGrantOverviewResponse(&page.Grants[i])
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

// Mine handles GET /vault-access/mine: the caller's own access.
func (h *VaultAccessHandler) Mine(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	mine, err := h.access.Mine(r.Context(), scope.ID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to read your access."))
		return
	}
	out := dto.MyAccessResponse{FullAccess: mine.FullAccess, Grants: make([]dto.GrantOverviewResponse, len(mine.Grants))}
	for i := range mine.Grants {
		out.Grants[i] = toGrantOverviewResponse(&mine.Grants[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Export handles GET /vault-access/export: the filtered grants as CSV,
// streamed (up to service.GrantExportMaxRows) and audited.
func (h *VaultAccessHandler) Export(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	f, ok := grantFilter(w, r.URL.Query())
	if !ok {
		return
	}
	var cw *csv.Writer
	err := h.access.ExportGrants(r.Context(), scope.ID, f, func(grants []service.GrantOverview) error {
		if cw == nil {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition",
				fmt.Sprintf(`attachment; filename="vault-access-%s.csv"`, time.Now().UTC().Format("2006-01-02")))
			w.Header().Set("Cache-Control", "no-store")
			cw = csv.NewWriter(w)
			if err := cw.Write([]string{
				"vault", "vault_id", "name", "email", "role", "granted_by", "granted_at", "expires_at", "access_request_id", "group",
			}); err != nil {
				return err
			}
		}
		for i := range grants {
			g := &grants[i]
			expires, request := "", ""
			if g.ExpiresAt != nil {
				expires = g.ExpiresAt.UTC().Format(time.RFC3339)
			}
			if g.AccessRequestID != nil {
				request = g.AccessRequestID.String()
			}
			if err := cw.Write([]string{
				csvSafe(g.VaultName), g.VaultID.String(), csvSafe(g.FullName), csvSafe(g.Email), string(g.Role),
				csvSafe(g.GrantedByEmail), g.CreatedAt.UTC().Format(time.RFC3339), expires, request, csvSafe(g.GroupName),
			}); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	})
	if err != nil && cw == nil {
		response.Error(w, httperr.FromService(err, "Failed to export vault access."))
	}
	// Once rows have gone out, a failure can only truncate the file.
}
