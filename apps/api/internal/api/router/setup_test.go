package router

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// The re-verification gate fails closed (Slice 4.4): without it, Setup
// refuses to build a router that would let sensitive actions through.
func TestSetup_RequiresTheReverifyGate(t *testing.T) {
	_, err := Setup(&Handlers{}, Middleware{}, RateLimits{}, zap.NewNop(), nil, nil, false)
	require.ErrorIs(t, err, errReverifyUnwired)
}
