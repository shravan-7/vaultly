package handler

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// AuditService is the consumer-owned port for the audit log viewer.
type AuditService interface {
	List(ctx context.Context, workspaceID uuid.UUID, f *service.AuditFilter, cursor string, limit int) (service.AuditPage, error)
	Actors(ctx context.Context, workspaceID uuid.UUID) ([]service.AuditActor, error)
	KnownSecrets(ctx context.Context, workspaceID, actorID uuid.UUID, limit, offset int) (service.KnownSecretPage, error)
	MarkChanged(ctx context.Context, workspaceID, personID, secretID, userID uuid.UUID) error
}

// AuditHandler serves /audit-logs (Slice 1.7), behind RequireWorkspace.
type AuditHandler struct {
	audit AuditService
	log   *zap.Logger
}

// NewAuditHandler returns an AuditHandler.
func NewAuditHandler(audit AuditService, log *zap.Logger) *AuditHandler {
	return &AuditHandler{audit: audit, log: log}
}

// exportMaxRows bounds one CSV export.
const exportMaxRows = 10_000

func toAuditResponse(e *service.AuditEntry) dto.AuditLogResponse {
	out := dto.AuditLogResponse{
		ID:            e.ID.String(),
		ActorEmail:    e.ActorEmail,
		Action:        e.Action,
		ResourceType:  e.ResourceType,
		ResourceLabel: e.ResourceLabel,
		IPAddress:     e.IPAddress,
		UserAgent:     e.UserAgent,
		Metadata:      json.RawMessage(e.Metadata),
		CreatedAt:     e.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if len(out.Metadata) == 0 {
		out.Metadata = json.RawMessage("{}")
	}
	if e.ActorID != nil {
		id := e.ActorID.String()
		out.ActorID = &id
	}
	if e.ResourceID != nil {
		id := e.ResourceID.String()
		out.ResourceID = &id
	}
	return out
}

// auditFilter parses the filter query; writes a 400 on a malformed value.
func auditFilter(w http.ResponseWriter, q url.Values) (*service.AuditFilter, bool) {
	f := &service.AuditFilter{Action: q.Get("action"), ResourceType: q.Get("resource_type")}
	if f.ResourceType == "" {
		f.ResourceType = q.Get("resourceType")
	}
	parseID := func(names ...string) (*uuid.UUID, bool) {
		for _, n := range names {
			if raw := q.Get(n); raw != "" {
				id, err := uuid.Parse(raw)
				if err != nil {
					response.Error(w, apperrors.ValidationError(n+" must be a UUID.", n))
					return nil, false
				}
				return &id, true
			}
		}
		return nil, true
	}
	parseTime := func(name string) (*time.Time, bool) {
		raw := q.Get(name)
		if raw == "" {
			return nil, true
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Error(w, apperrors.ValidationError(name+" must be an ISO 8601 timestamp.", name))
			return nil, false
		}
		return &t, true
	}
	var ok bool
	ids := []struct {
		dst   **uuid.UUID
		names []string
	}{
		{&f.ActorID, []string{"actor_id", "actorId"}},
		{&f.ResourceID, []string{"resource_id", "resourceId"}},
		{&f.VaultID, []string{"vault_id", "vaultId"}},
		{&f.SubjectID, []string{"subject_id", "subjectId"}},
	}
	for i := range ids {
		if *ids[i].dst, ok = parseID(ids[i].names...); !ok {
			return nil, false
		}
	}
	if f.From, ok = parseTime("from"); !ok {
		return nil, false
	}
	if f.To, ok = parseTime("to"); !ok {
		return nil, false
	}
	return f, true
}

// List handles GET /audit-logs: one cursor page, newest first.
func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f, ok := auditFilter(w, q)
	if !ok {
		return
	}
	limit := 0
	if n, err := strconv.Atoi(q.Get("limit")); err == nil {
		limit = n
	}
	page, err := h.audit.List(r.Context(), scope.ID, f, q.Get("cursor"), limit)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to read the audit log."))
		return
	}
	out := make([]dto.AuditLogResponse, len(page.Entries))
	for i := range page.Entries {
		out[i] = toAuditResponse(&page.Entries[i])
	}
	if limit <= 0 {
		limit = service.AuditDefaultLimit
	}
	response.SuccessWithMeta(w, http.StatusOK, out, dto.CursorMeta{
		NextCursor: page.NextCursor, HasMore: page.HasMore, Limit: min(limit, service.AuditMaxLimit),
	})
}

// Actors handles GET /audit-logs/actors: who appears in the log.
func (h *AuditHandler) Actors(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	actors, err := h.audit.Actors(r.Context(), scope.ID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to read the audit log."))
		return
	}
	out := make([]dto.AuditActorResponse, len(actors))
	for i := range actors {
		out[i] = dto.AuditActorResponse{ID: actors[i].ID.String(), Email: actors[i].Email}
	}
	response.Success(w, http.StatusOK, out)
}

// KnownSecrets handles GET /audit-logs/actors/{id}/secrets?page=&perPage=: the
// secrets whose values that person has had, those still to change first.
func (h *AuditHandler) KnownSecrets(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	actorID, ok := pathUUID(w, r, "id", "Person")
	if !ok {
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	page, err := h.audit.KnownSecrets(r.Context(), scope.ID, actorID, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list the secrets."))
		return
	}
	out := make([]dto.KnownSecretResponse, len(page.Secrets))
	for i := range page.Secrets {
		s := &page.Secrets[i]
		out[i] = dto.KnownSecretResponse{
			ID: s.ID.String(), VaultID: s.VaultID.String(), VaultName: s.VaultName, Label: s.Label,
			Type: string(s.Type), Trashed: s.Trashed, KnownAt: formatTime(s.KnownAt), Changed: s.Changed,
			VaultTrashed: s.VaultTrashed, MarkedDone: s.MarkedDone,
		}
	}
	response.SuccessWithMeta(w, http.StatusOK, out, dto.KnownSecretsMeta{
		Meta: pagination.NewMeta(p, page.Total), ToChange: page.ToChange,
	})
}

// MarkChanged handles POST /audit-logs/actors/{id}/secrets/{sid}/done: takes
// the secret off that person's list without a new value.
func (h *AuditHandler) MarkChanged(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	personID, ok := pathUUID(w, r, "id", "Person")
	if !ok {
		return
	}
	secretID, ok := pathUUID(w, r, "sid", "Secret")
	if !ok {
		return
	}
	if err := h.audit.MarkChanged(r.Context(), scope.ID, personID, secretID, userID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to mark the secret as done."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{"message": "Marked as done."})
}

// Export handles GET /audit-logs/export: the filtered log as CSV (up to
// exportMaxRows), streamed page by page.
func (h *AuditHandler) Export(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	f, ok := auditFilter(w, r.URL.Query())
	if !ok {
		return
	}
	// The first page is read before any byte is written, so a failure is
	// still a clean JSON error.
	page, err := h.audit.List(r.Context(), scope.ID, f, "", service.AuditMaxLimit)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to export the audit log."))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="audit-log-%s.csv"`, time.Now().UTC().Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	if werr := cw.Write([]string{"time", "actor", "action", "resource_type", "resource_id", "resource", "ip_address", "user_agent", "metadata"}); werr != nil {
		return // the client went away
	}
	written := 0
	for {
		for i := range page.Entries {
			e := &page.Entries[i]
			resID := ""
			if e.ResourceID != nil {
				resID = e.ResourceID.String()
			}
			if werr := cw.Write([]string{
				e.CreatedAt.UTC().Format(time.RFC3339), e.ActorEmail, e.Action, e.ResourceType, resID,
				csvSafe(e.ResourceLabel), e.IPAddress, csvSafe(e.UserAgent), string(e.Metadata),
			}); werr != nil {
				return // the client went away
			}
			written++
		}
		if !page.HasMore || written >= exportMaxRows {
			break
		}
		if page, err = h.audit.List(r.Context(), scope.ID, f, page.NextCursor, service.AuditMaxLimit); err != nil {
			// Headers are gone; the truncated file is the best we can do.
			h.log.Error("audit export page", zap.Error(err), middleware.RequestIDField(w))
			break
		}
	}
	cw.Flush()
}

// csvSafe defuses spreadsheet formula injection: a cell starting with = + -
// @ (or tab/CR) is prefixed with a quote so it opens as text.
func csvSafe(s string) string {
	if s != "" && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@' || s[0] == '\t' || s[0] == '\r') {
		return "'" + s
	}
	return s
}
