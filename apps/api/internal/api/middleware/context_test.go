package middleware

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserIDFromContext_RoundTrip(t *testing.T) {
	id := uuid.MustParse("12345678-1234-1234-1234-123456789012")
	ctx := WithUserID(context.Background(), id)

	got, err := UserIDFromContext(ctx)
	require.NoError(t, err)
	assert.Equal(t, id, got)
}

func TestUserIDFromContext_Absent(t *testing.T) {
	_, err := UserIDFromContext(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, errUserIDNotInContext)
}
