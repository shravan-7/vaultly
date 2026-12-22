package keyprovider

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	attempts       = 4
	attemptTimeout = 10 * time.Second
	maxAnswer      = 1 << 20
)

// newClient trusts roots, or the system's when nil. It follows no redirect:
// that would send the token and the key to wherever it points.
func newClient(roots *x509.CertPool) *http.Client {
	return &http.Client{
		Timeout: attemptTimeout,
		Transport: &http.Transport{
			Proxy:           http.ProxyFromEnvironment,
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// postJSON posts in and reads the answer into out. A server that is down, busy
// or still starting is tried again: at boot, everything starts at once.
func postJSON(ctx context.Context, client *http.Client, url string, header http.Header, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrProvider, err)
	}
	for attempt := 1; ; attempt++ {
		again, err := postOnce(ctx, client, url, header, body, out)
		if err == nil {
			return nil
		}
		if !again || attempt == attempts {
			return fmt.Errorf("%w: %w", ErrProvider, err)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %w", ErrProvider, err)
		case <-time.After(retryWait << (attempt - 1)):
		}
	}
}

// retryWait doubles after each attempt. A variable for the tests.
var retryWait = 500 * time.Millisecond

var errStatus = errors.New("refused")

func postOnce(ctx context.Context, client *http.Client, url string, header http.Header, body []byte, out any) (again bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header = header.Clone()
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close() //nolint:errcheck // read to the end
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return true, err
	}
	if resp.StatusCode != http.StatusOK {
		again = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return again, fmt.Errorf("%w: %s%s", errStatus, resp.Status, reason(answer))
	}
	if json.Unmarshal(answer, out) != nil {
		// Not the decoder's error: it can quote the answer, which holds a key.
		return false, fmt.Errorf("%w: the answer isn't the expected JSON", errStatus)
	}
	return false, nil
}

// reason is why, in Vault's or Google's words.
func reason(answer []byte) string {
	var vault struct {
		Errors []string `json:"errors"`
	}
	if json.Unmarshal(answer, &vault) == nil && len(vault.Errors) > 0 {
		return fmt.Sprintf(": %q", vault.Errors)
	}
	var google struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(answer, &google) == nil && google.Error.Message != "" {
		return fmt.Sprintf(": %q", google.Error.Message)
	}
	return ""
}
