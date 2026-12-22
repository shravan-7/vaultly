package auditstream

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

func someEntries() []service.AuditStreamEntry {
	at := time.Date(2026, 12, 22, 10, 0, 0, 123456789, time.UTC)
	return []service.AuditStreamEntry{
		{ID: "one", Timestamp: at, Action: "secret.viewed", Source: service.AuditSourceWorkspace, Resource: &service.AuditResource{Type: "secret", Label: "Émile's\nkey"}},
		{ID: "two", Timestamp: at, Action: "user.disabled", Source: service.AuditSourceInstance},
	}
}

func TestHTTP(t *testing.T) {
	var got string
	var header http.Header
	status := http.StatusAccepted
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got, header = string(body), r.Header.Clone()
		w.WriteHeader(status)
	}))
	defer srv.Close()
	sink, err := New(&Config{URL: srv.URL + "/in", HeaderName: "Authorization", HeaderValue: "Splunk abc"})
	require.NoError(t, err)
	require.NoError(t, sink.Send(t.Context(), someEntries()))
	assert.Equal(t, "application/x-ndjson", header.Get("Content-Type"))
	assert.Equal(t, "Splunk abc", header.Get("Authorization"))
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	require.Len(t, lines, 2)
	var e service.AuditStreamEntry
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &e))
	assert.Equal(t, someEntries()[0], e)

	status = http.StatusServiceUnavailable
	require.ErrorContains(t, sink.Send(t.Context(), someEntries()), "503")
}

// The URL and the header may hold the collector's token.
func TestHTTP_KeepsItsToken(t *testing.T) {
	var followed atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	sink, err := New(&Config{URL: srv.URL + "/token-in-path"})
	require.NoError(t, err)
	err = sink.Send(t.Context(), someEntries())
	require.ErrorIs(t, err, errRedirect)
	assert.NotContains(t, err.Error(), "token-in-path")
	assert.False(t, followed.Load())

	srv.Close()
	err = sink.Send(t.Context(), someEntries())
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "token-in-path")
}

// caFile writes the test server's own certificate as the private CA.
func caFile(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600))
	return path
}

// syslogServer reads one connection's octet-counted messages, then ends it
// as end says.
func syslogServer(t *testing.T, tlsConfig *tls.Config, end func(net.Conn)) (addr string, messages <-chan []string) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsConfig)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	out := make(chan []string, 1)
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		r := bufio.NewReader(conn)
		var got []string
		for {
			var n int
			if _, scanErr := fmt.Fscanf(r, "%d ", &n); scanErr != nil {
				break
			}
			msg := make([]byte, n)
			if _, readErr := io.ReadFull(r, msg); readErr != nil {
				break
			}
			got = append(got, string(msg))
		}
		end(conn)
		out <- got
	}()
	return ln.Addr().String(), out
}

func TestSyslog(t *testing.T) {
	web := httptest.NewTLSServer(http.NotFoundHandler()) // for its certificate
	defer web.Close()
	addr, messages := syslogServer(t, web.TLS, func(c net.Conn) { _ = c.Close() })
	sink, err := New(&Config{URL: "syslog+tls://" + addr, CAFile: caFile(t, web), WebURL: "https://vault.example.com"})
	require.NoError(t, err)
	require.NoError(t, sink.Send(t.Context(), someEntries()))
	got := <-messages
	require.Len(t, got, 2)
	const head = `<110>1 2026-12-22T10:00:00.123456Z vault.example.com vaultly - secret.viewed - `
	require.True(t, strings.HasPrefix(got[0], head), got[0])
	var e service.AuditStreamEntry
	require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(got[0], head)), &e))
	assert.Equal(t, "one", e.ID)
	assert.NotContains(t, got[0], "\n")
	assert.Regexp(t, `^<110>1 \S+ \S+ vaultly - user\.disabled - \{`, got[1])
}

func TestSyslog_Failures(t *testing.T) {
	web := httptest.NewTLSServer(http.NotFoundHandler())
	defer web.Close()

	// A server nobody vouches for gets nothing.
	addr, _ := syslogServer(t, web.TLS, func(c net.Conn) { _ = c.Close() })
	sink, err := New(&Config{URL: "syslog+tls://" + addr})
	require.NoError(t, err)
	require.Error(t, sink.Send(t.Context(), someEntries()))

	// One that resets the connection may not have read it all.
	addr, _ = syslogServer(t, web.TLS, func(c net.Conn) {
		tcp, ok := c.(*tls.Conn).NetConn().(*net.TCPConn)
		if ok {
			_ = tcp.SetLinger(0)
			_ = tcp.Close()
		}
	})
	sink, err = New(&Config{URL: "syslog+tls://" + addr, CAFile: caFile(t, web)})
	require.NoError(t, err)
	require.Error(t, sink.Send(t.Context(), someEntries()))
}

// A server that never reads hasn't got anything, however long it's given;
// and ending the context ends the wait.
func TestSyslog_NeverRead(t *testing.T) {
	web := httptest.NewTLSServer(http.NotFoundHandler())
	defer web.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", web.TLS)
	require.NoError(t, err)
	defer ln.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				if tlsConn, ok := conn.(*tls.Conn); ok && tlsConn.HandshakeContext(context.Background()) == nil {
					<-done
				}
				_ = conn.Close()
			}()
		}
	}()
	sink, err := New(&Config{URL: "syslog+tls://" + ln.Addr().String(), CAFile: caFile(t, web)})
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	require.Error(t, sink.Send(ctx, someEntries()))

	ctx, cancel = context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, cancel)
	began := time.Now()
	require.Error(t, sink.Send(ctx, someEntries()))
	assert.Less(t, time.Since(began), 5*time.Second)
}

func TestNew_CAFile(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(empty, []byte("nothing"), 0o600))
	_, err := New(&Config{URL: "https://siem.example.com", CAFile: empty})
	require.ErrorIs(t, err, errCAFile)
	_, err = New(&Config{URL: "https://siem.example.com", CAFile: empty + ".missing"})
	require.Error(t, err)
}

func TestPrintUSASCII(t *testing.T) {
	assert.Equal(t, "-", printUSASCII("é \n", 32))
	assert.Equal(t, "ab", printUSASCII("a b\x00c", 2))
}
