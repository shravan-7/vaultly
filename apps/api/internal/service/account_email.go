package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
)

// Account email lifetimes and pacing (Slice 2.1, ADR-040).
const (
	// EmailVerificationTTL is how long a verification link stays valid.
	EmailVerificationTTL = 24 * time.Hour
	// PasswordResetTTL is how long a password-reset link stays valid.
	PasswordResetTTL = time.Hour
	// AccountEmailCooldown is the least time between two emails of one kind
	// to one account, so nobody can flood an inbox through our sender.
	AccountEmailCooldown = time.Minute
)

// AccountEmailKind names an account email. The mail outbox maps each kind to
// its template and link.
type AccountEmailKind string

// Account email kinds.
const (
	AccountEmailVerify        AccountEmailKind = "verify_email"
	AccountEmailPasswordReset AccountEmailKind = "password_reset"
)

// AccountEmail is one account email to deliver: who gets it and the
// single-use token its link carries.
type AccountEmail struct {
	Kind      AccountEmailKind
	To        string
	Name      string
	Token     string
	ExpiresAt time.Time
}

// AccountMailer hands an account email to the delivery pipeline. It returns
// once the email is queued, not sent; the worker sends it (ADR-040).
type AccountMailer interface {
	SendAccountEmail(ctx context.Context, email *AccountEmail) error
}

// EmailCooldown paces account emails. Start begins a cooldown for key and
// reports true, or reports false and the time left if one is running.
type EmailCooldown interface {
	Start(ctx context.Context, key string, d time.Duration) (started bool, retryAfter time.Duration, err error)
}

var (
	// ErrEmailAlreadyVerified is returned when a verification email is asked
	// for an account whose email is already verified.
	ErrEmailAlreadyVerified = errors.New("email already verified")

	errUnknownAccountEmail = errors.New("unknown account email kind")
)

// EmailCooldownError is returned when an email of the same kind went to the
// account less than AccountEmailCooldown ago.
type EmailCooldownError struct {
	RetryAfter time.Duration
}

func (e *EmailCooldownError) Error() string {
	return fmt.Sprintf("email sent recently; retry in %s", e.RetryAfter.Round(time.Second))
}

// AccountEmails issues single-use account tokens and queues the emails that
// carry them, paced per account and kind. UserService owns the decisions of
// when to send; this owns how.
type AccountEmails struct {
	tokens   SingleUseTokenStore
	mailer   AccountMailer
	cooldown EmailCooldown
	log      *zap.Logger
}

// NewAccountEmails returns AccountEmails over the token store, the mail
// outbox and the cooldown.
func NewAccountEmails(tokens SingleUseTokenStore, mailer AccountMailer, cooldown EmailCooldown, log *zap.Logger) *AccountEmails {
	return &AccountEmails{tokens: tokens, mailer: mailer, cooldown: cooldown, log: log}
}

// tokenKinds maps each email to the single-use token kind it carries and
// that token's lifetime.
var tokenKinds = map[AccountEmailKind]struct {
	kind SingleUseKind
	ttl  time.Duration
}{
	AccountEmailVerify:        {KindEmailVerification, EmailVerificationTTL},
	AccountEmailPasswordReset: {KindPasswordReset, PasswordResetTTL},
}

// Send issues a fresh token of the email's kind for user and queues the
// email. A running cooldown returns *EmailCooldownError and sends nothing.
// If the cooldown store is down it sends anyway: the auth rate limit still
// bounds the rate, and a lost email is worse than an extra one.
func (a *AccountEmails) Send(ctx context.Context, kind AccountEmailKind, user *User) error {
	spec, ok := tokenKinds[kind]
	if !ok {
		return fmt.Errorf("%w: %q", errUnknownAccountEmail, kind)
	}
	key := cooldownKey(kind, user.ID)
	started, retryAfter, err := a.cooldown.Start(ctx, key, AccountEmailCooldown)
	switch {
	case err != nil:
		a.log.Warn("email cooldown unavailable; sending without it", zap.String("kind", string(kind)), zap.Error(err))
	case !started:
		return &EmailCooldownError{RetryAfter: retryAfter}
	}

	token, err := opaquetoken.Generate(spec.ttl)
	if err != nil {
		return err
	}
	if _, err := a.tokens.Create(ctx, spec.kind, user.ID, token.Hash, token.ExpiresAt); err != nil {
		return err
	}
	return a.mailer.SendAccountEmail(ctx, &AccountEmail{
		Kind:      kind,
		To:        user.Email,
		Name:      user.FullName,
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	})
}

// cooldownKey is per account and kind; it holds no email address.
func cooldownKey(kind AccountEmailKind, userID uuid.UUID) string {
	return "mail:" + string(kind) + ":" + userID.String()
}
