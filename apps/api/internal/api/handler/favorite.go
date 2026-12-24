package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// FavoriteService is the consumer-owned port for the favorite handler
// (ADR-014). *service.FavoriteService satisfies it.
type FavoriteService interface {
	AtHand(ctx context.Context, workspaceID uuid.UUID) (service.SecretsAtHand, error)
	Add(ctx context.Context, workspaceID, secretID uuid.UUID) error
	Remove(ctx context.Context, workspaceID, secretID uuid.UUID) error
}

// FavoriteHandler serves the caller's shortcuts to secrets (ADR-091).
type FavoriteHandler struct {
	favorites FavoriteService
}

// NewFavoriteHandler returns a FavoriteHandler.
func NewFavoriteHandler(favorites FavoriteService) *FavoriteHandler {
	return &FavoriteHandler{favorites: favorites}
}

func toAtHandResponse(in []service.SecretAtHand) []dto.SecretAtHandResponse {
	out := make([]dto.SecretAtHandResponse, len(in))
	for i := range in {
		s := &in[i]
		out[i] = dto.SecretAtHandResponse{
			ID: s.ID.String(), VaultID: s.VaultID.String(), VaultName: s.VaultName, Type: string(s.Type), Label: s.Label,
		}
	}
	return out
}

// AtHand handles GET /secrets/at-hand.
func (h *FavoriteHandler) AtHand(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	got, err := h.favorites.AtHand(r.Context(), scope.ID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list your secrets."))
		return
	}
	response.Success(w, http.StatusOK, dto.SecretsAtHandResponse{
		Favorites: toAtHandResponse(got.Favorites), Recent: toAtHandResponse(got.Recent),
	})
}

// Add handles PUT /secrets/{sid}/favorite.
func (h *FavoriteHandler) Add(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, h.favorites.Add, "Added to your favorites.")
}

// Remove handles DELETE /secrets/{sid}/favorite.
func (h *FavoriteHandler) Remove(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, h.favorites.Remove, "Removed from your favorites.")
}

func (h *FavoriteHandler) change(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, workspaceID, secretID uuid.UUID) error, message string) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "sid", "Secret")
	if !ok {
		return
	}
	if err := fn(r.Context(), scope.ID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to change your favorites."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: message})
}
