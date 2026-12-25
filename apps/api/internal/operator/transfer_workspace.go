package operator

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/shravan-7/vaultly/internal/service"
)

// TransferWorkspaceActor is how the workspace's audit log names the operator.
const TransferWorkspaceActor = "operator (migrate transfer-workspace)"

// WorkspaceTransferrer is what TransferWorkspace needs;
// *service.TakeoverService satisfies it.
type WorkspaceTransferrer interface {
	Preview(ctx context.Context, slug, email string) (service.Takeover, error)
	TakeOver(ctx context.Context, t *service.Takeover, actorLabel string) error
}

// TransferWorkspace makes the member with email the owner of the workspace
// with slug, for when its owner is gone (ADR-100), after the operator types
// its address back unless yes.
func TransferWorkspace(ctx context.Context, w WorkspaceTransferrer, slug, email string, yes bool, in io.Reader, out io.Writer) error {
	p := &printer{w: out}
	t, err := w.Preview(ctx, slug, email)
	switch {
	case errors.Is(err, service.ErrWorkspaceNotFound):
		return fmt.Errorf("%w: %s", ErrNoWorkspace, slug)
	case errors.Is(err, service.ErrUserNotFound):
		return fmt.Errorf("%w: %s", ErrNoAccount, email)
	case errors.Is(err, service.ErrNoChange):
		p.printf("%s already owns %s.\n", email, t.Workspace.Name)
		return p.err
	case err != nil:
		return fmt.Errorf("%s: %w", email, err)
	}
	if !yes {
		p.printf("%s (%s) belongs to %s.\n", t.Workspace.Name, slug, t.From.Email)
		p.printf("%s, %s now, will own it: they can open everything in it, and delete it.\n", t.To.Email, t.To.Role)
		p.printf("%s becomes an admin; the new owner can remove them.\n", t.From.Email)
		p.printf("Type the workspace's address to hand it over: ")
		typed, readErr := readLine(bufio.NewReader(in))
		if readErr != nil {
			return readErr
		}
		if typed != slug {
			return ErrNotConfirmed
		}
	}
	if err := w.TakeOver(ctx, &t, TransferWorkspaceActor); err != nil {
		return err
	}
	p.printf("%s now owns %s. Let them know", t.To.Email, t.Workspace.Name)
	if !t.To.TwoFactorEnabled {
		p.printf(": they'll be asked to set up two-factor authentication first")
	}
	p.printf(".\n")
	return p.err
}
