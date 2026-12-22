// Package auditstream sends audit entries to the operator's log collector
// (Slice 10.4, ADR-076): JSON lines over HTTP, or syslog (RFC 5424) over TLS.
package auditstream

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/service"
)

const (
	timeout = 30 * time.Second
	// closeWait is how long a syslog server gets to close its side.
	closeWait         = 5 * time.Second
	defaultSyslogPort = "6514"
)

var (
	errCAFile   = errors.New("AUDIT_STREAM_CA_FILE holds no PEM certificate")
	errScheme   = errors.New("AUDIT_STREAM_URL: unknown scheme")
	errRedirect = errors.New("the collector redirects; set AUDIT_STREAM_URL to where it leads")
)

// Config says where entries go. HeaderName is empty without a header, CAFile
// without a private CA. WebURL's host names this instance in syslog.
type Config struct {
	URL, HeaderName, HeaderValue, CAFile, WebURL string
}

// New returns the sink for the URL's scheme.
func New(c *Config) (service.AuditSink, error) {
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, errScheme // the parse error would echo the URL
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if c.CAFile != "" {
		pem, err := os.ReadFile(c.CAFile)
		if err != nil {
			return nil, fmt.Errorf("AUDIT_STREAM_CA_FILE: %w", err)
		}
		tlsConfig.RootCAs = x509.NewCertPool()
		if !tlsConfig.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errCAFile
		}
	}
	switch u.Scheme {
	case "http", "https":
		return newHTTPSink(c, tlsConfig), nil
	case config.SchemeSyslogTLS:
		return newSyslogSink(u, c.WebURL, tlsConfig), nil
	}
	return nil, errScheme
}

// httpSink posts entries as JSON lines, one object per line.
type httpSink struct {
	client *http.Client
	c      Config
}

func newHTTPSink(c *Config, tlsConfig *tls.Config) *httpSink {
	return &httpSink{c: *c, client: &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, TLSClientConfig: tlsConfig, ForceAttemptHTTP2: true,
			IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 10 * time.Second,
		},
		// The header's token is for the URL the operator wrote.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}}
}

// Send posts the entries; any 2xx means the collector has them.
func (s *httpSink) Send(ctx context.Context, entries []service.AuditStreamEntry) error {
	var body bytes.Buffer
	enc := json.NewEncoder(&body) // ends each with a newline
	for i := range entries {
		if err := enc.Encode(&entries[i]); err != nil {
			return fmt.Errorf("encode entry %s: %w", entries[i].ID, err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.c.URL, &body)
	if err != nil {
		return errScheme
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	req.Header.Set("User-Agent", "Vaultly-Audit-Stream")
	if s.c.HeaderName != "" {
		req.Header.Set(s.c.HeaderName, s.c.HeaderValue)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		// *url.Error repeats the URL, which may hold a token.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("send to the collector: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // nothing more is read
	// Read, so the connection can be used again.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) //nolint:errcheck // the status says it all
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("the collector answered %d", resp.StatusCode) //nolint:err113 // for the log
	}
	return nil
}

// syslogSink sends each entry as an RFC 5424 message over TLS (RFC 5425).
type syslogSink struct {
	addr, host string
	dialer     tls.Dialer
}

func newSyslogSink(u *url.URL, webURL string, tlsConfig *tls.Config) *syslogSink {
	port := u.Port()
	if port == "" {
		port = defaultSyslogPort
	}
	host := "-"
	if web, err := url.Parse(webURL); err == nil && web.Hostname() != "" {
		host = web.Hostname()
	}
	return &syslogSink{
		addr: net.JoinHostPort(u.Hostname(), port), host: host,
		dialer: tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: tlsConfig},
	}
}

// Send writes the entries on one connection, ends it, and waits for the
// server to end its side: syslog has no other acknowledgement, and without
// one a connection reset would lose what was on its way.
func (s *syslogSink) Send(ctx context.Context, entries []service.AuditStreamEntry) error {
	var out bytes.Buffer
	for i := range entries {
		msg, err := s.message(&entries[i])
		if err != nil {
			return err
		}
		out.WriteString(strconv.Itoa(len(msg)))
		out.WriteByte(' ')
		out.Write(msg)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, err := s.dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("connect to the syslog server: %w", err)
	}
	defer raw.Close() //nolint:errcheck // ended below
	conn, ok := raw.(*tls.Conn)
	if !ok {
		return errScheme
	}
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("syslog: %w", err)
	}
	if _, err = conn.Write(out.Bytes()); err != nil {
		return fmt.Errorf("write to the syslog server: %w", err)
	}
	if err = conn.CloseWrite(); err != nil {
		return fmt.Errorf("end the syslog connection: %w", err)
	}
	if err = conn.SetReadDeadline(time.Now().Add(closeWait)); err != nil {
		return fmt.Errorf("syslog: %w", err)
	}
	if _, err = io.Copy(io.Discard, conn); err != nil && !closedQuietly(err) {
		return fmt.Errorf("the syslog server broke off: %w", err)
	}
	return nil
}

// closedQuietly: servers that close without TLS's goodbye, or keep their
// side open, have read what they were sent; a reset one may not have.
func closedQuietly(err error) bool {
	var netErr net.Error
	return errors.Is(err, io.ErrUnexpectedEOF) || (errors.As(err, &netErr) && netErr.Timeout())
}

// priority is facility 13 (log audit), severity 6 (informational).
const priority = 13*8 + 6

// message is <PRI>1 TIMESTAMP HOSTNAME APP-NAME PROCID MSGID SD MSG, with
// the action as MSGID and the entry's JSON as MSG.
func (s *syslogSink) message(e *service.AuditStreamEntry) ([]byte, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("encode entry %s: %w", e.ID, err)
	}
	head := fmt.Sprintf("<%d>1 %s %s vaultly - %s - ", priority,
		e.Timestamp.UTC().Format("2006-01-02T15:04:05.000000Z"), printUSASCII(s.host, 255), printUSASCII(e.Action, 32))
	return append([]byte(head), body...), nil
}

// printUSASCII keeps a header field to what RFC 5424 allows in one.
func printUSASCII(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if r < 33 || r > 126 {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return "-"
	}
	return s[:min(len(s), most)]
}
