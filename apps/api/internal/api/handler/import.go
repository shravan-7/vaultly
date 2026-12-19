package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/importer"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// ImportService is the consumer-owned port for imports (Slice 9.1).
type ImportService interface {
	CanImport(ctx context.Context, workspaceID, vaultID uuid.UUID) error
	PreviewImport(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, rows []service.ImportRow, problems []service.ImportProblem) (service.ImportPlan, error)
	Import(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, vaultName, format string, rows []service.ImportRow, problems []service.ImportProblem) (service.ImportPlan, error)
}

// VaultNamer finds a vault, for the import's audit entry.
type VaultNamer interface {
	Get(ctx context.Context, workspaceID, id uuid.UUID) (service.Vault, error)
}

// ImportHandler serves /vaults/{id}/imports (Slice 9.1, ADR-070).
type ImportHandler struct {
	imports ImportService
	vaults  VaultNamer
	log     *zap.Logger
}

// NewImportHandler returns an ImportHandler.
func NewImportHandler(imports ImportService, vaults VaultNamer, log *zap.Logger) *ImportHandler {
	return &ImportHandler{imports: imports, vaults: vaults, log: log}
}

// maxImportBodyBytes bounds an import's body: the file (importer's 4 MiB)
// plus what JSON escaping adds to it.
const maxImportBodyBytes = 8 << 20

// Preview handles POST /vaults/{id}/imports/preview: what the file would
// create, and what it can't, without writing anything.
func (h *ImportHandler) Preview(w http.ResponseWriter, r *http.Request) {
	in, ok := h.read(w, r)
	if !ok {
		return
	}
	plan, err := h.imports.PreviewImport(r.Context(), in.workspaceID, in.vaultID, in.userID, in.parsed.Rows, in.parsed.Problems)
	if err != nil {
		h.fail(w, err)
		return
	}
	response.Success(w, http.StatusOK, toImportPlan(in.parsed.Headers, &plan, nil))
}

// Create handles POST /vaults/{id}/imports: the same file, imported.
func (h *ImportHandler) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := h.read(w, r)
	if !ok {
		return
	}
	if in.req.Format == string(importer.FormatCSV) && in.req.Mapping == nil {
		h.fail(w, service.InvalidFieldError("mapping", "map the columns before importing"))
		return
	}
	vault, err := h.vaults.Get(r.Context(), in.workspaceID, in.vaultID)
	if err != nil {
		h.fail(w, err)
		return
	}
	plan, err := h.imports.Import(r.Context(), in.workspaceID, in.vaultID, in.userID, vault.Name, in.req.Format, in.parsed.Rows, in.parsed.Problems)
	if errors.Is(err, service.ErrImportEmpty) {
		err = service.InvalidFieldError("content", "nothing in the file can be imported")
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	created := len(plan.Planned)
	response.Success(w, http.StatusCreated, toImportPlan(in.parsed.Headers, &plan, &created))
}

// importInput is a request read and its file parsed.
type importInput struct {
	workspaceID, vaultID, userID uuid.UUID
	req                          dto.ImportRequest
	parsed                       importer.Result
}

// read takes the scope and the body, and parses the file; on failure it
// has written the response.
func (h *ImportHandler) read(w http.ResponseWriter, r *http.Request) (importInput, bool) {
	var in importInput
	ws, ok := workspaceScope(w, r)
	if !ok {
		return in, false
	}
	if in.vaultID, ok = pathUUID(w, r, "id", "vault"); !ok {
		return in, false
	}
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Caller missing."))
		return in, false
	}
	in.workspaceID, in.userID = ws.ID, userID
	// Who may import is known before the body is read or parsed.
	if err = h.imports.CanImport(r.Context(), in.workspaceID, in.vaultID); err != nil {
		h.fail(w, err)
		return in, false
	}
	if !bindJSONUpTo(w, r, &in.req, maxImportBodyBytes) {
		return in, false
	}
	in.parsed, err = importer.Parse(importer.Format(in.req.Format), in.req.Content, importOptions(&in.req))
	if e, isFileErr := importer.IsError(err); isFileErr {
		err = service.InvalidFieldError("content", e.Reason)
	}
	if err != nil {
		h.fail(w, err)
		return in, false
	}
	return in, true
}

func toImportPlan(headers []string, plan *service.ImportPlan, created *int) dto.ImportPlanResponse {
	out := dto.ImportPlanResponse{
		Headers:  headers,
		Planned:  make([]dto.ImportPlannedResponse, len(plan.Planned)),
		Problems: make([]dto.ImportProblemResponse, len(plan.Problems)),
		Created:  created,
	}
	for i := range plan.Planned {
		p := &plan.Planned[i]
		out.Planned[i] = dto.ImportPlannedResponse{
			Row: p.Row, Label: p.Label, Type: string(p.Type), Fields: p.Fields, CustomFields: p.CustomFields, Tags: p.Tags,
		}
		if out.Planned[i].Tags == nil {
			out.Planned[i].Tags = []string{}
		}
	}
	for i := range plan.Problems {
		out.Problems[i] = dto.ImportProblemResponse(plan.Problems[i])
	}
	return out
}

func importOptions(req *dto.ImportRequest) *importer.Options {
	opts := &importer.Options{EnvMode: importer.EnvMode(req.EnvMode), Label: req.Label}
	if m := req.Mapping; m != nil {
		opts.Mapping = &importer.Mapping{
			Type: service.SecretType(m.Type), Label: m.Label, Fields: m.Fields,
			Description: m.Description, Tags: m.Tags, Rest: m.Rest,
		}
	}
	return opts
}

func (h *ImportHandler) fail(w http.ResponseWriter, err error) {
	// Never logs the file: errors carry reasons and ids only.
	writeServiceError(w, h.log, err, "Failed to import.")
}
