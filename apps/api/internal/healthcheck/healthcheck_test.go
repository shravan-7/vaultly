package healthcheck

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalURL(t *testing.T) {
	for addr, want := range map[string]string{
		":8081":          "http://127.0.0.1:8081/healthz",
		"0.0.0.0:8081":   "http://127.0.0.1:8081/healthz",
		"[::]:8081":      "http://127.0.0.1:8081/healthz",
		"127.0.0.1:9000": "http://127.0.0.1:9000/healthz",
		"[::1]:9000":     "http://[::1]:9000/healthz",
	} {
		got, err := LocalURL(addr, "/healthz")
		require.NoError(t, err, addr)
		assert.Equal(t, want, got, addr)
	}
	_, err := LocalURL("8081", "/healthz")
	require.Error(t, err)
}

func TestProbe(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	defer srv.Close()

	require.NoError(t, Probe(t.Context(), srv.URL))
	assert.Equal(t, 0, Main(srv.URL))

	status = http.StatusServiceUnavailable
	require.ErrorIs(t, Probe(t.Context(), srv.URL), errUnhealthy)
	assert.Equal(t, 1, Main(srv.URL))

	srv.Close()
	require.Error(t, Probe(t.Context(), srv.URL), "nothing listening")
}
