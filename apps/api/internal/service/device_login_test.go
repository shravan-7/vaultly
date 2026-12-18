package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewUserCode(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := newUserCode()
		require.NoError(t, err)
		assert.Regexp(t, `^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`, code)
		seen[code] = true
	}
	assert.Greater(t, len(seen), 195, "codes are random")
}

func TestNormalizeUserCode(t *testing.T) {
	for _, in := range []string{"BCDF-GHJK", "bcdfghjk", " bcdf ghjk "} {
		got, ok := NormalizeUserCode(in)
		assert.True(t, ok, in)
		assert.Equal(t, "BCDF-GHJK", got, in)
	}
	for _, in := range []string{"", "BCDF-GHJ", "BCDF-GHJKL", "ABCD-EFGH", "BCDF_GHJK", strings.Repeat("B", 300)} {
		_, ok := NormalizeUserCode(in)
		assert.False(t, ok, in)
	}
}

// fakeDeviceStore answers Poll with a fixed state or error.
type fakeDeviceStore struct {
	DeviceLoginStore
	state string
	uid   uuid.UUID
	err   error
}

func (f fakeDeviceStore) Poll(context.Context, []byte, time.Duration) (string, uuid.UUID, error) {
	return f.state, f.uid, f.err
}

func TestDeviceLoginService_Poll(t *testing.T) {
	uid := uuid.New()
	for name, c := range map[string]struct {
		store   fakeDeviceStore
		wantUID uuid.UUID
		wantErr error
	}{
		"approved":  {fakeDeviceStore{state: DeviceLoginApproved, uid: uid}, uid, nil},
		"pending":   {fakeDeviceStore{state: DeviceLoginPending}, uuid.Nil, ErrDeviceLoginPending},
		"denied":    {fakeDeviceStore{state: DeviceLoginDenied}, uuid.Nil, ErrDeviceLoginDenied},
		"slow down": {fakeDeviceStore{err: ErrDeviceLoginSlowDown}, uuid.Nil, ErrDeviceLoginSlowDown},
		"gone":      {fakeDeviceStore{err: ErrDeviceLoginNotFound}, uuid.Nil, ErrDeviceLoginExpired},
	} {
		got, err := NewDeviceLoginService(c.store).Poll(t.Context(), "device-code")
		assert.Equal(t, c.wantUID, got, name)
		if c.wantErr == nil {
			require.NoError(t, err, name)
		} else {
			require.ErrorIs(t, err, c.wantErr, name)
		}
	}
	_, err := NewDeviceLoginService(fakeDeviceStore{}).Poll(t.Context(), "")
	assert.ErrorIs(t, err, ErrDeviceLoginExpired, "an empty code is never looked up")
}
