package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// InstanceAdmin is what the admin area needs; *service.InstanceAdminService
// satisfies it.
type InstanceAdmin interface {
	IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error)
	ListUsers(ctx context.Context, adminID uuid.UUID, filter service.InstanceUserFilter, page int) (service.InstanceUserPage, error)
	ListAudit(ctx context.Context, adminID uuid.UUID, before *service.InstanceAuditCursor) ([]service.InstanceAuditEntry, error)
	SetDisabled(ctx context.Context, adminID, userID uuid.UUID, disabled bool) error
	SetAdmin(ctx context.Context, adminID, userID uuid.UUID, admin bool) error
	ResetTwoFactor(ctx context.Context, adminID, userID uuid.UUID) (service.TwoFactorReset, error)
	ResendVerification(ctx context.Context, adminID, userID uuid.UUID) error
}

// AdminHandler serves the admin area, /admin (Slice 9.3, ADR-071).
type AdminHandler struct {
	admin    InstanceAdmin
	users    UserGetter
	settings dto.InstanceSettingsResponse
	jobs     func() jobs.Health
	log      *zap.Logger
}

// UserGetter loads an account; *service.UserService satisfies it.
type UserGetter interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (service.User, error)
}

// NewAdminHandler returns an AdminHandler. settings is the configuration
// shown (see InstanceSettings); readJobs reads the worker's health.
func NewAdminHandler(admin InstanceAdmin, users UserGetter, settings *dto.InstanceSettingsResponse, readJobs func() jobs.Health, log *zap.Logger) *AdminHandler {
	return &AdminHandler{admin: admin, users: users, settings: *settings, jobs: readJobs, log: log}
}

// RequireAdmin lets through only a live, enabled instance admin with
// two-factor on: the admin area can lock people out, so it gets the same
// protection as a workspace owner (ADR-052).
func (h *AdminHandler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := middleware.UserIDFromContext(r.Context())
		if err != nil {
			response.Error(w, apperrors.Unauthorized("Authentication required."))
			return
		}
		user, err := h.users.GetUserByID(r.Context(), userID)
		if err != nil {
			response.Error(w, httperr.FromService(err, "Failed to check the caller."))
			return
		}
		if !user.IsInstanceAdmin || user.Disabled {
			response.Error(w, httperr.FromService(service.ErrNotInstanceAdmin, ""))
			return
		}
		if !user.TwoFactorEnabled() {
			response.Error(w, apperrors.New(apperrors.ErrTwoFactorRequired,
				"Instance admins need two-factor authentication. Set it up to continue.", http.StatusForbidden))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// caller is the signed-in admin; RequireAdmin has checked them.
func caller(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Authentication required."))
		return uuid.Nil, false
	}
	return id, true
}

func (h *AdminHandler) fail(w http.ResponseWriter, err error) {
	response.Error(w, httperr.FromService(err, "Something went wrong."))
}

// ListUsers handles GET /admin/users?q=&page=&sso=unlinked.
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	adminID, ok := caller(w, r)
	if !ok {
		return
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	if page > maxAdminPage {
		response.Error(w, apperrors.ValidationError("There aren't that many pages.", "page"))
		return
	}
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		response.Error(w, apperrors.ValidationError("The search is too long.", "q"))
		return
	}
	filter := service.InstanceUserFilter{Q: q, SSOUnlinked: r.URL.Query().Get("sso") == "unlinked"}
	res, err := h.admin.ListUsers(r.Context(), adminID, filter, page)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := dto.AdminUserListResponse{Users: make([]dto.AdminUserResponse, len(res.Users)), Total: res.Total, Page: page, PageSize: service.InstanceUserPageSize}
	for i := range res.Users {
		out.Users[i] = adminUser(&res.Users[i])
	}
	response.Success(w, http.StatusOK, out)
}

func adminUser(u *service.InstanceUser) dto.AdminUserResponse {
	methods := make([]string, 0, 1+len(u.Providers))
	if u.HasPassword {
		methods = append(methods, "password")
	}
	methods = append(methods, u.Providers...)
	workspaces := u.Workspaces
	if workspaces == nil {
		workspaces = []string{}
	}
	return dto.AdminUserResponse{
		ID: u.ID.String(), Email: u.Email, FullName: u.FullName, CreatedAt: formatTime(u.CreatedAt),
		EmailVerified: u.EmailVerified, SignInMethods: methods, TOTPEnabled: u.TOTPEnabled, EmailOTPEnabled: u.EmailOTPEnabled, PasskeysEnabled: u.PasskeysEnabled,
		IsInstanceAdmin: u.IsInstanceAdmin, DisabledAt: optFormat(u.DisabledAt), LastSeenAt: optFormat(u.LastSeenAt), Workspaces: workspaces,
		OwnedWorkspaces: append([]string{}, u.OwnedWorkspaces...),
	}
}

func optFormat(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

// act runs an action on the account in the path and answers 204.
func (h *AdminHandler) act(w http.ResponseWriter, r *http.Request, do func(ctx context.Context, adminID, userID uuid.UUID) error) {
	adminID, ok := caller(w, r)
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "id", "user")
	if !ok {
		return
	}
	if err := do(r.Context(), adminID, userID); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Disable handles POST /admin/users/{id}/disable.
func (h *AdminHandler) Disable(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, func(ctx context.Context, a, u uuid.UUID) error { return h.admin.SetDisabled(ctx, a, u, true) })
}

// Enable handles POST /admin/users/{id}/enable.
func (h *AdminHandler) Enable(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, func(ctx context.Context, a, u uuid.UUID) error { return h.admin.SetDisabled(ctx, a, u, false) })
}

// Promote handles PUT /admin/users/{id}/admin.
func (h *AdminHandler) Promote(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, func(ctx context.Context, a, u uuid.UUID) error { return h.admin.SetAdmin(ctx, a, u, true) })
}

// Demote handles DELETE /admin/users/{id}/admin.
func (h *AdminHandler) Demote(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, func(ctx context.Context, a, u uuid.UUID) error { return h.admin.SetAdmin(ctx, a, u, false) })
}

// ResendVerification handles POST /admin/users/{id}/verification.
func (h *AdminHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	h.act(w, r, h.admin.ResendVerification)
}

// ResetTwoFactor handles POST /admin/users/{id}/two-factor-reset.
func (h *AdminHandler) ResetTwoFactor(w http.ResponseWriter, r *http.Request) {
	adminID, ok := caller(w, r)
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "id", "user")
	if !ok {
		return
	}
	res, err := h.admin.ResetTwoFactor(r.Context(), adminID, userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	response.Success(w, http.StatusOK, dto.AdminTwoFactorResetResponse{
		Authenticator: res.User.TOTPEnabled, EmailCodes: res.User.EmailOTPEnabled, Passkeys: res.User.PasskeysEnabled, BackupCodes: res.BackupCodes, Emailed: res.Emailed,
	})
}

// Audit handles GET /admin/audit?cursor=: the instance audit log, newest
// first.
func (h *AdminHandler) Audit(w http.ResponseWriter, r *http.Request) {
	adminID, ok := caller(w, r)
	if !ok {
		return
	}
	before, err := parseInstanceCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		response.Error(w, apperrors.ValidationError("The cursor isn't valid.", "cursor"))
		return
	}
	entries, err := h.admin.ListAudit(r.Context(), adminID, before)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := dto.InstanceAuditListResponse{Entries: make([]dto.InstanceAuditEntryResponse, len(entries))}
	for i := range entries {
		e := &entries[i]
		meta := map[string]any{}
		if len(e.Metadata) > 0 {
			if err := json.Unmarshal(e.Metadata, &meta); err != nil {
				meta = map[string]any{} // written by us as an object; never expected
			}
		}
		out.Entries[i] = dto.InstanceAuditEntryResponse{
			ID: e.ID.String(), Actor: e.ActorLabel, ActorID: optUUID(e.ActorID), Action: e.Action,
			TargetUserID: optUUID(e.TargetUserID), TargetEmail: e.TargetEmail, Metadata: meta, CreatedAt: formatTime(e.CreatedAt),
		}
	}
	if len(entries) == service.InstanceAuditPageSize {
		last := entries[len(entries)-1]
		c := strconv.FormatInt(last.CreatedAt.UnixMicro(), 10) + "." + last.ID.String()
		out.NextCursor = &c
	}
	response.Success(w, http.StatusOK, out)
}

var errBadCursor = errors.New("bad cursor")

// maxAdminPage bounds the users page, so its offset can't overflow.
const maxAdminPage = 1_000_000

// The cursor's time must be one Postgres can hold and the log can have.
var (
	cursorMin = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	cursorMax = time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC)
)

// parseInstanceCursor reads "<unix microseconds>.<id>", the last entry
// of the previous page.
func parseInstanceCursor(s string) (*service.InstanceAuditCursor, error) {
	if s == "" {
		return nil, nil //nolint:nilnil // no cursor: the first page
	}
	at, id, ok := strings.Cut(s, ".")
	if !ok {
		return nil, errBadCursor
	}
	micros, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return nil, errBadCursor
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, errBadCursor
	}
	at2 := time.UnixMicro(micros)
	if at2.Before(cursorMin) || at2.After(cursorMax) {
		return nil, errBadCursor
	}
	return &service.InstanceAuditCursor{At: at2, ID: uid}, nil
}

func optUUID(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

// Settings handles GET /admin/settings: the configuration in effect and
// the worker's health.
func (h *AdminHandler) Settings(w http.ResponseWriter, _ *http.Request) {
	out := h.settings
	health := h.jobs()
	out.Jobs = jobHealth(&health)
	response.Success(w, http.StatusOK, out)
}

func jobHealth(j *jobs.Health) dto.JobHealthResponse {
	out := dto.JobHealthResponse{
		Workers: make([]dto.JobWorkerResponse, len(j.Workers)), Queues: make([]dto.JobQueueResponse, len(j.Queues)),
		Schedules: make([]dto.JobScheduleResponse, len(j.Schedules)), Error: j.Error,
	}
	for i := range j.Workers {
		wk := &j.Workers[i]
		out.Workers[i] = dto.JobWorkerResponse{StartedAt: formatTime(wk.Started), Status: wk.Status, Concurrency: wk.Concurrency, Busy: wk.Busy}
	}
	for i := range j.Queues {
		q := &j.Queues[i]
		out.Queues[i] = dto.JobQueueResponse{
			Name: q.Name, Pending: q.Pending, Active: q.Active, Scheduled: q.Scheduled, Retry: q.Retry, Archived: q.Archived,
			ProcessedToday: q.ProcessedToday, FailedToday: q.FailedToday, LatencySeconds: q.Latency.Seconds(), Paused: q.Paused,
		}
	}
	for i := range j.Schedules {
		s := &j.Schedules[i]
		var prev *time.Time
		if !s.Prev.IsZero() {
			prev = &s.Prev
		}
		out.Schedules[i] = dto.JobScheduleResponse{Task: s.Task, Spec: s.Spec, NextAt: formatTime(s.Next), PrevAt: optFormat(prev)}
	}
	return out
}

// auditStreamKind says how the audit log is streamed, never where: the URL
// may hold a token.
func auditStreamKind(rawURL string) string {
	if rawURL == "" {
		return "off"
	}
	if u, err := url.Parse(rawURL); err == nil && u.Scheme == config.SchemeSyslogTLS {
		return "syslog"
	}
	return "http"
}

// InstanceSettings is the configuration the admin area shows: an
// allowlist of settings that say nothing secret. No key, password, token,
// client secret or connection string is read here.
func InstanceSettings(cfg *config.Config, version string) dto.InstanceSettingsResponse {
	providers := []string{"password"}
	if cfg.GoogleEnabled() {
		providers = append(providers, "google")
	}
	if cfg.GitHubEnabled() {
		providers = append(providers, "github")
	}
	if cfg.OIDCEnabled() {
		providers = append(providers, "oidc")
	}
	domains := cfg.SignupAllowedDomains
	if domains == nil {
		domains = []string{}
	}
	out := dto.InstanceSettingsResponse{
		Version: version, WebURL: cfg.AppWebURL, SignupMode: cfg.SignupMode, SignupDomains: domains, SignInProviders: providers,
		ShareLinksEnabled: cfg.ShareLinksEnabled,
		Mail:              dto.InstanceMailSettings{Driver: cfg.MailDriver, FromAddress: cfg.EmailFromAddress, FromName: cfg.EmailFromName},
		ExportStorage:     cfg.ExportStorage, TrashRetentionDays: cfg.TrashRetentionDays, MasterKeyID: cfg.VaultMasterKeyID,
		AuditRetentionDays: cfg.AuditRetentionDays, AuditStream: auditStreamKind(cfg.AuditStreamURL),
	}
	if cfg.MailDriver == config.MailDriverSMTP {
		out.Mail.SMTPServer = cfg.SMTPAddr
	}
	if cfg.ExportStorage == config.ExportStorageS3 {
		out.ExportBucket = cfg.S3Bucket
	}
	if cfg.OIDCEnabled() {
		// The issuer and client id are public: the provider's discovery
		// document and every authorization URL show them.
		out.OIDC = &dto.InstanceOIDCSettings{
			Issuer: cfg.OIDCIssuerURL, ClientID: cfg.OIDCClientID, DisplayName: cfg.OIDCDisplayName,
			TrustEmail: cfg.OIDCTrustEmail, SSORequired: cfg.SSORequired,
		}
	}
	return out
}
