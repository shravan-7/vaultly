package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// ServiceAccountManager is the service account handler's port;
// *service.ServiceAccountService satisfies it.
type ServiceAccountManager interface {
	List(ctx context.Context, workspaceID uuid.UUID) ([]service.ServiceAccount, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (service.ServiceAccountDetail, error)
	Create(ctx context.Context, workspaceID uuid.UUID, name string, role service.WorkspaceRole) (service.ServiceAccount, error)
	Update(ctx context.Context, workspaceID, id uuid.UUID, in service.ServiceAccountUpdate) (service.ServiceAccount, error)
	Delete(ctx context.Context, workspaceID, id uuid.UUID) error
	CreateToken(ctx context.Context, workspaceID, id uuid.UUID, name string, expiresAt *time.Time) (service.CreatedServiceToken, error)
	RevokeToken(ctx context.Context, workspaceID, id, tokenID uuid.UUID) error
}

// ServiceAccountHandler serves /service-accounts (Slice 8.1, ADR-065).
type ServiceAccountHandler struct {
	accounts ServiceAccountManager
}

// NewServiceAccountHandler returns a ServiceAccountHandler.
func NewServiceAccountHandler(accounts ServiceAccountManager) *ServiceAccountHandler {
	return &ServiceAccountHandler{accounts: accounts}
}

func toServiceAccountResponse(sa *service.ServiceAccount) dto.ServiceAccountResponse {
	return dto.ServiceAccountResponse{
		ID: sa.ID.String(), Name: sa.Name, Role: string(sa.Role),
		LiveTokens: sa.LiveTokens, VaultGrants: sa.VaultGrants, LastUsedAt: formatOptTime(sa.LastUsedAt),
		CreatedByName: sa.CreatedByName, CreatedAt: formatTime(sa.CreatedAt),
	}
}

func toServiceTokenResponse(t *service.ServiceToken) dto.ServiceTokenResponse {
	return dto.ServiceTokenResponse{
		ID: t.ID.String(), Name: t.Name, Prefix: t.Prefix,
		ExpiresAt: formatOptTime(t.ExpiresAt), LastUsedAt: formatOptTime(t.LastUsedAt),
		RevokedAt: formatOptTime(t.RevokedAt), CreatedByName: t.CreatedByName, CreatedAt: formatTime(t.CreatedAt),
	}
}

// accountInScope reads the workspace and the {id} path parameter.
func accountInScope(w http.ResponseWriter, r *http.Request) (workspaceID, id uuid.UUID, ok bool) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok = pathUUID(w, r, "id", "Service account")
	return scope.ID, id, ok
}

func (h *ServiceAccountHandler) fail(w http.ResponseWriter, err error, msg string) {
	response.Error(w, httperr.FromService(err, msg))
}

// List handles GET /service-accounts.
func (h *ServiceAccountHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	accounts, err := h.accounts.List(r.Context(), scope.ID)
	if err != nil {
		h.fail(w, err, "Failed to list service accounts.")
		return
	}
	out := make([]dto.ServiceAccountResponse, len(accounts))
	for i := range accounts {
		out[i] = toServiceAccountResponse(&accounts[i])
	}
	response.Success(w, http.StatusOK, map[string]any{"serviceAccounts": out})
}

// Get handles GET /service-accounts/{id}: the account and its tokens.
func (h *ServiceAccountHandler) Get(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := accountInScope(w, r)
	if !ok {
		return
	}
	d, err := h.accounts.Get(r.Context(), workspaceID, id)
	if err != nil {
		h.fail(w, err, "Failed to load the service account.")
		return
	}
	tokens := make([]dto.ServiceTokenResponse, len(d.Tokens))
	for i := range d.Tokens {
		tokens[i] = toServiceTokenResponse(&d.Tokens[i])
	}
	response.Success(w, http.StatusOK, dto.ServiceAccountDetailResponse{
		ServiceAccountResponse: toServiceAccountResponse(&d.ServiceAccount), Tokens: tokens,
	})
}

// Create handles POST /service-accounts.
func (h *ServiceAccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.CreateServiceAccountRequest
	if !bindJSON(w, r, &req) {
		return
	}
	sa, err := h.accounts.Create(r.Context(), scope.ID, req.Name, service.WorkspaceRole(req.Role))
	if err != nil {
		h.fail(w, err, "Failed to create the service account.")
		return
	}
	response.Success(w, http.StatusCreated, toServiceAccountResponse(&sa))
}

// Update handles PATCH /service-accounts/{id}.
func (h *ServiceAccountHandler) Update(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := accountInScope(w, r)
	if !ok {
		return
	}
	var req dto.UpdateServiceAccountRequest
	if !bindJSON(w, r, &req) {
		return
	}
	in := service.ServiceAccountUpdate{Name: req.Name}
	if req.Role != nil {
		role := service.WorkspaceRole(*req.Role)
		in.Role = &role
	}
	sa, err := h.accounts.Update(r.Context(), workspaceID, id, in)
	if err != nil {
		h.fail(w, err, "Failed to update the service account.")
		return
	}
	response.Success(w, http.StatusOK, toServiceAccountResponse(&sa))
}

// Delete handles DELETE /service-accounts/{id}.
func (h *ServiceAccountHandler) Delete(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := accountInScope(w, r)
	if !ok {
		return
	}
	if err := h.accounts.Delete(r.Context(), workspaceID, id); err != nil {
		h.fail(w, err, "Failed to delete the service account.")
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Service account deleted."})
}

// CreateToken handles POST /service-accounts/{id}/tokens. The response is
// the only time the token's value is returned.
func (h *ServiceAccountHandler) CreateToken(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := accountInScope(w, r)
	if !ok {
		return
	}
	var req dto.CreateServiceTokenRequest
	if !bindJSON(w, r, &req) {
		return
	}
	t, err := h.accounts.CreateToken(r.Context(), workspaceID, id, req.Name, req.ExpiresAt)
	if err != nil {
		h.fail(w, err, "Failed to create the token.")
		return
	}
	response.Success(w, http.StatusCreated, dto.CreatedServiceTokenResponse{
		ServiceTokenResponse: toServiceTokenResponse(&t.ServiceToken), Token: t.Value,
	})
}

// RevokeToken handles DELETE /service-accounts/{id}/tokens/{tokenId}.
func (h *ServiceAccountHandler) RevokeToken(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := accountInScope(w, r)
	if !ok {
		return
	}
	tokenID, ok := pathUUID(w, r, "tokenId", "Token")
	if !ok {
		return
	}
	if err := h.accounts.RevokeToken(r.Context(), workspaceID, id, tokenID); err != nil {
		h.fail(w, err, "Failed to revoke the token.")
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Token revoked."})
}
