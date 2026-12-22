package webhook

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/shravan-7/vaultly/internal/service"
)

const (
	// Timeout bounds a whole request, the response's first bytes included.
	Timeout = 10 * time.Second
	// maxResponse is how much of a response is kept, to show.
	maxResponse = 1024
)

var errAddressRefused = errors.New("address refused")

// Sender posts webhook requests. The address is checked as the connection
// is made, on the IP it resolved to, so a name that changes what it
// resolves to between a check and the request gains nothing. Redirects
// aren't followed and no proxy is used, for the same reason.
type Sender struct {
	https, http *http.Client
}

// NewSender returns a Sender limited by policy.
func NewSender(policy Policy) *Sender {
	return &Sender{https: newClient(policy, true), http: newClient(policy, false)}
}

func newClient(policy Policy, https bool) *http.Client {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !policy.Permits(ap.Addr(), https) {
				return errAddressRefused
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: Timeout,
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            dialer.DialContext,
			ForceAttemptHTTP2:      true,
			TLSHandshakeTimeout:    5 * time.Second,
			MaxIdleConnsPerHost:    2,
			IdleConnTimeout:        30 * time.Second,
			MaxResponseHeaderBytes: 64 << 10,
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Send posts body to rawURL. It never returns an error: what went wrong is
// part of the result, in words that don't repeat the URL (it may hold a
// credential) or the address it resolved to.
func (s *Sender) Send(ctx context.Context, rawURL string, header map[string]string, body []byte) service.WebhookResult {
	start := time.Now()
	res := s.send(ctx, rawURL, header, body)
	res.Duration = time.Since(start)
	return res
}

func (s *Sender) send(ctx context.Context, rawURL string, header map[string]string, body []byte) service.WebhookResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return service.WebhookResult{Error: "The URL isn't valid"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Vaultly-Webhooks")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	client := s.http
	if req.URL.Scheme == "https" {
		client = s.https
	}
	resp, err := client.Do(req)
	if err != nil {
		return service.WebhookResult{Error: describe(err)}
	}
	defer resp.Body.Close() //nolint:errcheck // nothing more is read
	// A body that breaks off still leaves a status to go by.
	got, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponse)) //nolint:errcheck // see above
	return service.WebhookResult{Status: resp.StatusCode, Body: printable(got)}
}

// printable makes a response safe to store and show as text.
func printable(b []byte) string {
	return strings.ReplaceAll(strings.ToValidUTF8(string(b), "\uFFFD"), "\x00", "")
}

func describe(err error) string {
	var (
		urlErr *url.Error
		dnsErr *net.DNSError
		tlsErr *tls.CertificateVerificationError
	)
	switch {
	case errors.Is(err, errAddressRefused), errors.As(err, &dnsErr) && !dnsErr.Timeout():
		// One answer for both, or it would tell which names exist inside
		// the instance's network.
		return "Refused: the host name doesn't resolve to an address this webhook may reach"
	case errors.As(err, &urlErr) && urlErr.Timeout():
		return "Timed out"
	case errors.As(err, &tlsErr):
		return "The TLS certificate isn't valid"
	default:
		return "Couldn't connect"
	}
}
