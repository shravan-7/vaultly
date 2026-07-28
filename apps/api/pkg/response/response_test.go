package response_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// Error responses must not carry a "data" field. With Data omitempty, an error
// response emits only the error body; a present-but-null "data":null would read
// as "the operation returned null," which is misleading on an error path.
func TestError_OmitsDataField(t *testing.T) {
	w := httptest.NewRecorder()

	response.Error(w, apperrors.NotFound("no such thing"))

	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Contains(t, body, "error")
	_, hasData := body["data"]
	assert.False(t, hasData, "error response must not emit a data field (got %s)", w.Body.String())
}

// Success responses always set Data, so omitempty must not drop it.
func TestSuccess_IncludesDataField(t *testing.T) {
	w := httptest.NewRecorder()

	response.Success(w, http.StatusOK, map[string]any{"hello": "world"})

	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Contains(t, body, "data")
}
