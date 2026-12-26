package password

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A hash waits while as many as are allowed are being made, and is made then.
func TestHasher_WaitsForASlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHasher(Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
		assert.LessOrEqual(t, cap(h.slots), maxHashes)
		hash, err := h.Hash("secret")
		require.NoError(t, err)
		require.Empty(t, h.slots, "a slot is given back")

		for range cap(h.slots) {
			h.slots <- struct{}{}
		}
		var matched, done bool
		go func() { matched, done = h.Check("secret", hash), true }()
		synctest.Wait()
		assert.False(t, done)
		<-h.slots
		synctest.Wait()
		assert.True(t, done)
		assert.True(t, matched)
	})
}
