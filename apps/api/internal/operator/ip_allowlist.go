package operator

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/shravan-7/vaultly/internal/service"
)

// ClearIPAllowlistActor is how the workspace's audit log names the operator.
const ClearIPAllowlistActor = "operator (migrate clear-ip-allowlist)"

// ErrNoWorkspace: no workspace has the address given.
var ErrNoWorkspace = errors.New("no workspace has this address")

// IPAllowlistClearer is what ClearIPAllowlist needs;
// *service.WorkspaceService satisfies it.
type IPAllowlistClearer interface {
	ClearIPAllowlist(ctx context.Context, slug, actorLabel string) (service.Workspace, error)
}

// ClearIPAllowlist lets the workspace with slug be used from anywhere again
// (Slice 12.3, ADR-083), after the operator types its address back unless
// yes.
func ClearIPAllowlist(ctx context.Context, c IPAllowlistClearer, slug string, yes bool, in io.Reader, out io.Writer) error {
	p := &printer{w: out}
	if !yes {
		p.printf("People and service accounts will be able to use the workspace %s from any address.\n", slug)
		p.printf("Type its address to remove its IP allowlist: ")
		typed, err := readLine(bufio.NewReader(in))
		if err != nil {
			return err
		}
		if typed != slug {
			return ErrNotConfirmed
		}
	}
	ws, err := c.ClearIPAllowlist(ctx, slug, ClearIPAllowlistActor)
	switch {
	case errors.Is(err, service.ErrWorkspaceNotFound):
		return fmt.Errorf("%w: %s", ErrNoWorkspace, slug)
	case errors.Is(err, service.ErrNoChange):
		p.printf("%s has no IP allowlist.\n", ws.Name)
		return p.err
	case err != nil:
		return err
	}
	p.printf("%s can be used from any address. Its owner can set a new list in its settings.\n", ws.Name)
	return p.err
}
