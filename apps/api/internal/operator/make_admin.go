package operator

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/shravan-7/vaultly/internal/service"
)

// MakeAdminActor is how the instance audit log names the operator's grant.
const MakeAdminActor = "operator (migrate make-admin)"

// AdminGranter is what MakeAdmin needs; *service.OperatorGrant satisfies it.
type AdminGranter interface {
	Grant(ctx context.Context, email, actorLabel string) (service.User, error)
}

// MakeAdmin makes the account with email an instance admin (Slice 9.3,
// ADR-071), after the operator types the address back unless yes. An
// admin manages every account on the instance but sees no workspace's
// secrets by being one.
func MakeAdmin(ctx context.Context, g AdminGranter, email string, yes bool, in io.Reader, out io.Writer) error {
	p := &printer{w: out}
	if !yes {
		p.printf("%s will be able to disable accounts, reset two-factor and make other admins on this instance.\n", email)
		p.printf("Type the email address to make it an instance admin: ")
		typed, err := readLine(bufio.NewReader(in))
		if err != nil {
			return err
		}
		if !strings.EqualFold(typed, strings.TrimSpace(email)) {
			return ErrNotConfirmed
		}
	}
	user, err := g.Grant(ctx, email, MakeAdminActor)
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		return fmt.Errorf("%w: %s", ErrNoAccount, email)
	case errors.Is(err, service.ErrNoChange):
		p.printf("%s is already an instance admin.\n", user.Email)
		return p.err
	case err != nil:
		return err
	}
	if user.Disabled {
		p.printf("%s was disabled; it's enabled again.\n", user.Email)
	}
	p.printf("%s is an instance admin. They set up two-factor before using the admin area.\n", user.Email)
	return p.err
}
