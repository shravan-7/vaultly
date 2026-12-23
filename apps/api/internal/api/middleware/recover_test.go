package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func explode() { panic("boom") }

func TestRecover(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	log := zap.New(core, zap.AddStacktrace(zapcore.ErrorLevel))
	serve := func(h http.HandlerFunc) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		RequestID(Recover(log)(h)).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
		return rec
	}

	rec := serve(func(http.ResponseWriter, *http.Request) { explode() })
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"error":{"code":"internal_error","message":"Something went wrong."}}`, rec.Body.String())
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Contains(t, entry.Stack, "explode", "the stack names what panicked")
	assert.Equal(t, "boom", entry.ContextMap()["panic"])
	assert.Equal(t, rec.Header().Get(HeaderRequestID), entry.ContextMap()["request_id"])

	// Too late for a 500: what's sent stays as it is.
	rec = serve(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial"))
		explode()
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "partial", rec.Body.String())

	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		serve(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	})
	assert.Equal(t, 2, logs.Len(), "an abort isn't an error")
}
