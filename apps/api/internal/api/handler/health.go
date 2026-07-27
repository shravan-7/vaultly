package handler

import (
	"context"
	"net/http"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// Pinger is the narrow dependency the readiness probe needs: can we reach the
// datastore? *database.Pool satisfies it — its embedded *pgxpool.Pool exposes
// Ping — so the handler depends on a one-method port rather than the concrete
// pool or pgx, mirroring the consumer-owned ports elsewhere (ADR-014).
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler serves the process liveness and readiness probes. Liveness
// (/healthz) is a cheap "the process is up" check with no dependencies, so an
// orchestrator restarts only a dead process; readiness (/readyz) pings the
// datastore via Pinger so traffic is withheld from a pod that is up but cannot
// yet serve. Both go through the standard response envelope.
type HealthHandler struct {
	pinger Pinger
}

// NewHealthHandler creates a HealthHandler that uses pinger for readiness.
func NewHealthHandler(pinger Pinger) *HealthHandler {
	return &HealthHandler{pinger: pinger}
}

// GetHealth handles GET /healthz — a dependency-free liveness probe. It returns
// 200 while the process is running and never touches the datastore, so a store
// blip does not get the pod killed (use /readyz for dependency health).
func (h *HealthHandler) GetHealth(w http.ResponseWriter, _ *http.Request) {
	response.Success(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "vaultly-api",
	})
}

// GetReady handles GET /readyz — a readiness probe that pings the datastore. A
// reachable store yields 200; an unreachable one yields 503 so a load balancer
// stops routing before clients see failures.
func (h *HealthHandler) GetReady(w http.ResponseWriter, r *http.Request) {
	if err := h.pinger.Ping(r.Context()); err != nil {
		response.Error(w, apperrors.New(apperrors.ErrInternal, "datastore unreachable", http.StatusServiceUnavailable))
		return
	}
	response.Success(w, http.StatusOK, map[string]any{"status": "ready"})
}
