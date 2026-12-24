package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/pkg/response"
)

// TrashService is what the trash's handler needs.
type TrashService interface {
	Delete(ctx context.Context, workspaceID uuid.UUID, secretIDs, vaultIDs []uuid.UUID) (int, error)
}

// TrashHandler serves the trash as a whole. Restoring is by vault or secret.
type TrashHandler struct {
	trash TrashService
}

// NewTrashHandler returns a TrashHandler.
func NewTrashHandler(trash TrashService) *TrashHandler {
	return &TrashHandler{trash: trash}
}

// Delete handles POST /trash/delete: the named things, for good.
func (h *TrashHandler) Delete(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.DeleteFromTrashRequest
	if !bindJSON(w, r, &req) {
		return
	}
	n, err := h.trash.Delete(r.Context(), scope.ID, mustUUIDs(req.SecretIDs), mustUUIDs(req.VaultIDs))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to delete from the trash."))
		return
	}
	response.Success(w, http.StatusOK, dto.DeleteFromTrashResponse{Deleted: n})
}
