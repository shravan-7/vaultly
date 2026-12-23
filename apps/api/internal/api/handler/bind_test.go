package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBindJSON_LimitAndTrailingData(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		code int
		want string
	}{
		"fits":                      {`{"name":"a"}`, http.StatusOK, ""},
		"space after it":            {"{\"name\":\"a\"}\n ", http.StatusOK, ""},
		"another value after it":    {`{"name":"a"}{"name":"b"}`, http.StatusBadRequest, "validation_error"},
		"anything else after it":    {`{"name":"a"} x`, http.StatusBadRequest, "validation_error"},
		"over the limit":            {`{"name":"` + strings.Repeat("a", 2048) + `"}`, http.StatusRequestEntityTooLarge, "request_too_large"},
		"over the limit at the end": {`{"name":"a"}` + strings.Repeat(" ", 2048), http.StatusRequestEntityTooLarge, "request_too_large"},
	} {
		t.Run(name, func(t *testing.T) {
			var dst struct {
				Name string `json:"name"`
			}
			rec := httptest.NewRecorder()
			ok := bindJSONUpTo(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tc.body)), &dst, 1024)
			assert.Equal(t, tc.code == http.StatusOK, ok)
			assert.Equal(t, tc.code, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.want)
		})
	}
}
