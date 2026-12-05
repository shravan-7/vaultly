package ratelimit

import (
	"context"

	"github.com/google/uuid"
)

// FreePlanLimits implements middleware.PlanLimits while plans don't exist yet
// (ADR-028). Per the PRD every user gets a free personal workspace
// (ADR-005), so every user is on the free plan today and gets the free
// per-minute budget. When the workspace/plan slices land, a plan-aware
// implementation replaces this one, adding the Pro limit (PRD §17: 300/min)
// behind the same port.
type FreePlanLimits struct {
	// RPM is the free plan's authenticated requests per minute
	// (RATE_LIMIT_FREE_RPM).
	RPM int
}

// RequestsPerMinute returns the free-plan limit for every user.
func (f FreePlanLimits) RequestsPerMinute(context.Context, uuid.UUID) (int, error) {
	return f.RPM, nil
}
