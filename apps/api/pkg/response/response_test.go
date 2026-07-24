package response_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

func init() { gin.SetMode(gin.TestMode) }

// Error responses must not carry a "data" field. With Data omitempty, an error
// response emits only the error body; a present-but-null "data":null would read
// as "the operation returned null," which is misleading on an error path.
func TestError_OmitsDataField(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	response.Error(c, apperrors.NotFound("no such thing"))

	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Contains(t, body, "error")
	_, hasData := body["data"]
	assert.False(t, hasData, "error response must not emit a data field (got %s)", w.Body.String())
}

// Success responses always set Data, so omitempty must not drop it.
func TestSuccess_IncludesDataField(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	response.Success(c, http.StatusOK, gin.H{"hello": "world"})

	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Contains(t, body, "data")
}
