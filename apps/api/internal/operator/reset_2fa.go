// Package operator holds the conversations the operator's commands have:
// what they show, what they ask, and what they print once done. The
// commands themselves (cmd/migrate) only wire them to the database.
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

// ResetActor is how the instance audit log names the operator's reset.
const ResetActor = "operator (migrate reset-2fa)"

var (
	// ErrNotConfirmed: the operator didn't confirm, so nothing changed.
	ErrNotConfirmed = errors.New("not confirmed: nothing was changed")
	// ErrNoAccount: no live account uses the address.
	ErrNoAccount = errors.New("no account uses this email")
)

// TwoFactorResetter is what ResetTwoFactor needs;
// *service.TwoFactorResetService satisfies it.
type TwoFactorResetter interface {
	Preview(ctx context.Context, email string) (service.TwoFactorReset, error)
	Reset(ctx context.Context, email, actorLabel string) (service.TwoFactorReset, error)
}

// ResetTwoFactor shows what resetting email's two-factor will do, asks the
// operator to type the address back (unless yes), resets it, and prints
// what happened. Check who's asking out of band first: whoever holds the
// account's password and convinces the operator gets in.
func ResetTwoFactor(ctx context.Context, r TwoFactorResetter, email string, yes bool, in io.Reader, out io.Writer) error {
	plan, err := r.Preview(ctx, email)
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		return fmt.Errorf("%w: %s", ErrNoAccount, email)
	case errors.Is(err, service.ErrNoSecondFactor):
		return fmt.Errorf("%s: %w", plan.User.Email, err)
	case err != nil:
		return err
	}
	u := plan.User
	p := &printer{w: out}
	p.printf("Account:     %s <%s>\n", nameOr(u.FullName), u.Email)
	p.printf("Turns off:   %s\n", factors(&u, plan.BackupCodes))
	p.printf("Signs out:   every session\n")
	p.printf("Recorded in: the instance audit log and %d workspace audit log(s)\n", len(plan.Workspaces))
	p.printf("Have you confirmed, out of band, that the request comes from the account's owner?\n")
	if !yes {
		p.printf("Type the email address to reset its two-factor: ")
		line, readErr := bufio.NewReader(in).ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return readErr
		}
		if !strings.EqualFold(strings.TrimSpace(line), u.Email) {
			return ErrNotConfirmed
		}
	}
	done, err := r.Reset(ctx, u.Email, ResetActor)
	if err != nil {
		return err
	}
	p.printf("Two-factor reset for %s. They were signed out everywhere.\n", done.User.Email)
	if done.Emailed {
		p.printf("They were emailed; they sign in with their password and set two-factor up again.\n")
	} else {
		p.printf("No email was sent (REDIS_URL, APP_WEB_URL or the master key isn't set): tell them yourself.\n")
	}
	return p.err
}

// printer writes to the operator's terminal, keeping the first error.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, a ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, a...)
	}
}

func nameOr(name string) string {
	if name == "" {
		return "(no name)"
	}
	return name
}

func factors(u *service.User, backupCodes int) string {
	var parts []string
	if u.TOTPEnabled {
		parts = append(parts, "the authenticator app")
	}
	if u.EmailOTPEnabled {
		parts = append(parts, "email codes")
	}
	parts = append(parts, fmt.Sprintf("%d backup code(s)", backupCodes))
	return strings.Join(parts, ", ")
}
