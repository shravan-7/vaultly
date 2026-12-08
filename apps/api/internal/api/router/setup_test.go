package router

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/handler"
)

// The re-verification gate fails closed (Slice 4.4): without it, Setup
// refuses to build a router that would let sensitive actions through.
func TestSetup_RequiresTheReverifyGate(t *testing.T) {
	_, err := Setup(&Handlers{}, Middleware{}, RateLimits{}, zap.NewNop(), nil, nil, false)
	require.ErrorIs(t, err, errReverifyUnwired)
}

// So does the two-factor gate for owners and admins (Slice 4.5).
func TestSetup_RequiresTheManagerTwoFactorGates(t *testing.T) {
	pass := func(next http.Handler) http.Handler { return next }
	_, err := Setup(&Handlers{Reverify: &handler.ReverifyHandler{}}, Middleware{Reverified: pass}, RateLimits{}, zap.NewNop(), nil, nil, false)
	require.ErrorIs(t, err, errManagerTwoFactorUnwired)
}
