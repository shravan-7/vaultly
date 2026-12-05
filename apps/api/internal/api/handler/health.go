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
// orchestrator restarts only a dead process; readiness (/readyz) pings every
// backing store (Postgres and Redis) so traffic is withheld from a pod that is
// up but cannot yet serve. Both go through the standard response envelope.
type HealthHandler struct {
	pingers []Pinger
}

// NewHealthHandler creates a HealthHandler whose readiness requires every
// pinger to succeed.
func NewHealthHandler(pingers ...Pinger) *HealthHandler {
	return &HealthHandler{pingers: pingers}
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

// GetReady handles GET /readyz — a readiness probe that pings every backing
// store. All reachable yields 200; any unreachable yields 503 so a load
// balancer stops routing before clients see failures. Which store failed is
// not disclosed on this unauthenticated endpoint.
func (h *HealthHandler) GetReady(w http.ResponseWriter, r *http.Request) {
	for _, p := range h.pingers {
		if err := p.Ping(r.Context()); err != nil {
			response.Error(w, apperrors.New(apperrors.ErrInternal, "datastore unreachable", http.StatusServiceUnavailable))
			return
		}
	}
	response.Success(w, http.StatusOK, map[string]any{"status": "ready"})
}
