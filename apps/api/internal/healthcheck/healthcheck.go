// Package healthcheck probes a local health endpoint. The container images
// have no shell or curl, so each binary answers its own Compose health check
// with a `healthcheck` argument that runs Main.
package healthcheck

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// Timeout bounds one probe.
const Timeout = 3 * time.Second

var errUnhealthy = errors.New("unhealthy")

// Probe GETs url and succeeds on a 2xx reply.
func Probe(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("probe %s: %w", url, err)
	}
	defer resp.Body.Close() //nolint:errcheck // nothing to do with a close error
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%w: %s answered %d", errUnhealthy, url, resp.StatusCode)
	}
	return nil
}

// Main probes url and returns the process exit code: 0 when healthy.
func Main(url string) int {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	if err := Probe(ctx, url); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// LocalURL turns a listen address (":8081", "0.0.0.0:8081", "[::]:8081",
// "127.0.0.1:8081") into a URL for path on the loopback interface, where a
// probe in the same container reaches it.
func LocalURL(addr, path string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("parse address %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + path, nil
}
