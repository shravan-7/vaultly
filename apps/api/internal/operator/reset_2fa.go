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
	if !yes {
		if confirmErr := confirm(p, bufio.NewReader(in), u.Email); confirmErr != nil {
			return confirmErr
		}
	}
	done, err := r.Reset(ctx, u.Email, ResetActor)
	if err != nil {
		return err
	}
	p.printf("Two-factor reset for %s. They were signed out everywhere.\n", done.User.Email)
	switch {
	case done.Emailed:
		p.printf("They were emailed; they sign in with their password and set two-factor up again.\n")
	case done.EmailErr != nil:
		p.printf("The email to them failed (%v): tell them yourself.\n", done.EmailErr)
	default:
		p.printf("No email was sent (REDIS_URL, APP_WEB_URL or the master key isn't set): tell them yourself.\n")
	}
	return p.err
}

// confirm asks whether the request was checked out of band, then for the
// address typed back; anything else is ErrNotConfirmed.
func confirm(p *printer, answers *bufio.Reader, email string) error {
	p.printf("Have you confirmed, through a channel you already trust, that the account's owner asked for this? [y/N] ")
	checked, err := readLine(answers)
	if err != nil {
		return err
	}
	if !strings.EqualFold(checked, "y") && !strings.EqualFold(checked, "yes") {
		return ErrNotConfirmed
	}
	p.printf("Type the email address to reset its two-factor: ")
	typed, err := readLine(answers)
	if err != nil {
		return err
	}
	if !strings.EqualFold(typed, email) {
		return ErrNotConfirmed
	}
	return nil
}

// readLine reads one answer, trimmed. The end of input counts as an answer.
func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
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
	if u.PasskeysEnabled {
		parts = append(parts, "passkeys")
	}
	parts = append(parts, fmt.Sprintf("%d backup code(s)", backupCodes))
	return strings.Join(parts, ", ")
}
