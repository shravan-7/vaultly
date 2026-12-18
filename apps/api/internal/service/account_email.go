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

// Account email kinds. The first two carry a single-use token (Send); the
// notice carries none (Notify).
const (
	AccountEmailVerify          AccountEmailKind = "verify_email"
	AccountEmailPasswordReset   AccountEmailKind = "password_reset"
	AccountEmailPasswordChanged AccountEmailKind = "password_changed"
	// Account self-service (Slice 7.2): the link that confirms a new
	// address (sent to it), the notice to the old address once it's
	// changed, and the notice that the account was deleted.
	AccountEmailEmailChange AccountEmailKind = "email_change"
	// AccountEmailEmailChangeRequested tells the current address that a
	// move was asked for, before it happens.
	AccountEmailEmailChangeRequested AccountEmailKind = "email_change_requested"
	AccountEmailEmailChanged         AccountEmailKind = "email_changed"
	AccountEmailAccountDeleted       AccountEmailKind = "account_deleted"
	// AccountEmailNewSignIn: a browser the account hasn't used before
	// signed in (Slice 7.3).
	AccountEmailNewSignIn AccountEmailKind = "new_sign_in"
)

// AccountEmail is one account email to deliver: who gets it and, for the
// kinds that have one, the single-use token its link carries. It deliberately has no display name:
// whoever registers chooses the name, and the address isn't proven theirs
// until it's verified, so a name in the email would let anyone put their
// words in a genuine Vaultly email to someone else's inbox.
type AccountEmail struct {
	Kind      AccountEmailKind
	To        string
	Token     string
	ExpiresAt time.Time
	// Code is a one-time code the email shows (Slice 4.3, two-factor).
	Code string
	// NewEmail is the address an email_changed notice names: the old
	// address learns where the account went (Slice 7.2).
	NewEmail string
	// SignIn is what a new_sign_in notice describes (Slice 7.3).
	SignIn *SignInNotice
}

// AccountMailer hands an account email to the delivery pipeline. It returns
// once the email is queued, not sent; the worker sends it (ADR-040).
type AccountMailer interface {
	SendAccountEmail(ctx context.Context, email *AccountEmail) error
}

// EmailCooldown paces account emails. Start begins a cooldown for key and
// reports true, or reports false and the time left if one is running.
// Release ends it early, for an email that never went out.
type EmailCooldown interface {
	Start(ctx context.Context, key string, d time.Duration) (started bool, retryAfter time.Duration, err error)
	Release(ctx context.Context, key string) error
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
// email. Earlier tokens of the kind stop working, so only the newest link in
// the inbox does. A running cooldown returns *EmailCooldownError and sends
// nothing. If the cooldown store is down it sends anyway: the auth rate limit
// still bounds the rate, and a lost email is worse than an extra one. If the
// email can't be issued or queued, the cooldown is released so the user can
// ask again at once.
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

	if err := a.issueAndQueue(ctx, kind, spec.kind, spec.ttl, user); err != nil {
		if started {
			if relErr := a.cooldown.Release(ctx, key); relErr != nil {
				a.log.Warn("failed to release email cooldown", zap.String("kind", string(kind)), zap.Error(relErr))
			}
		}
		return err
	}
	return nil
}

// issueAndQueue replaces the user's pending tokens of tokenKind with a fresh
// one and queues the email carrying it.
func (a *AccountEmails) issueAndQueue(ctx context.Context, kind AccountEmailKind, tokenKind SingleUseKind, ttl time.Duration, user *User) error {
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return err
	}
	if err := a.tokens.RevokeAllForUser(ctx, tokenKind, user.ID); err != nil {
		return err
	}
	if _, err := a.tokens.Create(ctx, tokenKind, user.ID, token.Hash, token.ExpiresAt); err != nil {
		return err
	}
	return a.mailer.SendAccountEmail(ctx, &AccountEmail{
		Kind:      kind,
		To:        user.Email,
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	})
}

// Notify queues a notice: an email that carries no token and acts on
// nothing, such as "your password was changed". It isn't paced; the actions
// that trigger notices are already gated (a reset needs a valid token).
func (a *AccountEmails) Notify(ctx context.Context, kind AccountEmailKind, user *User) error {
	if _, carriesToken := tokenKinds[kind]; carriesToken {
		return fmt.Errorf("%w: %q carries a token; use Send", errUnknownAccountEmail, kind)
	}
	return a.mailer.SendAccountEmail(ctx, &AccountEmail{Kind: kind, To: user.Email})
}

// SendEmailChange emails a link that confirms newEmail as user's address
// (Slice 7.2). It goes to the new address, not the account's: following it
// proves the address is theirs. Paced like Send; store records the token.
func (a *AccountEmails) SendEmailChange(ctx context.Context, user *User, newEmail string, store func(ctx context.Context, token *opaquetoken.Token) error) error {
	key := cooldownKey(AccountEmailEmailChange, user.ID)
	started, retryAfter, err := a.cooldown.Start(ctx, key, AccountEmailCooldown)
	switch {
	case err != nil:
		a.log.Warn("email cooldown unavailable; sending without it", zap.String("kind", string(AccountEmailEmailChange)), zap.Error(err))
	case !started:
		return &EmailCooldownError{RetryAfter: retryAfter}
	}
	send := func() error {
		token, err := opaquetoken.Generate(EmailChangeTTL)
		if err != nil {
			return err
		}
		if err := store(ctx, token); err != nil {
			return err
		}
		return a.mailer.SendAccountEmail(ctx, &AccountEmail{
			Kind: AccountEmailEmailChange, To: newEmail, Token: token.Plain, ExpiresAt: token.ExpiresAt,
		})
	}
	if err := send(); err != nil {
		if started {
			if relErr := a.cooldown.Release(ctx, key); relErr != nil {
				a.log.Warn("failed to release email cooldown", zap.String("kind", string(AccountEmailEmailChange)), zap.Error(relErr))
			}
		}
		return err
	}
	return nil
}

// NotifyEmailChangeRequested tells the current address that someone asked
// to move the account to newEmail (Slice 7.2), so a stranger's request is
// noticed while the link can still be retired.
func (a *AccountEmails) NotifyEmailChangeRequested(ctx context.Context, user *User, newEmail string) error {
	return a.mailer.SendAccountEmail(ctx, &AccountEmail{Kind: AccountEmailEmailChangeRequested, To: user.Email, NewEmail: newEmail})
}

// NotifyNewSignIn tells the owner a browser the account hasn't used
// before signed in (Slice 7.3).
func (a *AccountEmails) NotifyNewSignIn(ctx context.Context, user *User, n *SignInNotice) error {
	return a.mailer.SendAccountEmail(ctx, &AccountEmail{Kind: AccountEmailNewSignIn, To: user.Email, SignIn: n})
}

// NotifyEmailChanged tells the old address that the account now uses
// newEmail (Slice 7.2). user is the account as it was.
func (a *AccountEmails) NotifyEmailChanged(ctx context.Context, user *User, newEmail string) error {
	return a.mailer.SendAccountEmail(ctx, &AccountEmail{Kind: AccountEmailEmailChanged, To: user.Email, NewEmail: newEmail})
}

// SendCode emails user a one-time code of kind, paced like Send, with a
// cooldown per scope (what the code is for): a running cooldown is
// *EmailCooldownError and nothing happens. prepare makes and stores the
// code once the cooldown has started; if it or the email fails, the
// cooldown is released.
func (a *AccountEmails) SendCode(ctx context.Context, kind AccountEmailKind, scope string, user *User, prepare func(ctx context.Context) (string, error)) error {
	key := cooldownKey(kind, user.ID) + ":" + scope
	started, retryAfter, err := a.cooldown.Start(ctx, key, AccountEmailCooldown)
	switch {
	case err != nil:
		a.log.Warn("email cooldown unavailable; sending without it", zap.String("kind", string(kind)), zap.Error(err))
	case !started:
		return &EmailCooldownError{RetryAfter: retryAfter}
	}
	release := func() {
		if started {
			if relErr := a.cooldown.Release(ctx, key); relErr != nil {
				a.log.Warn("failed to release email cooldown", zap.String("kind", string(kind)), zap.Error(relErr))
			}
		}
	}
	code, err := prepare(ctx)
	if err != nil {
		release()
		return err
	}
	if err := a.mailer.SendAccountEmail(ctx, &AccountEmail{Kind: kind, To: user.Email, Code: code, ExpiresAt: time.Now().Add(EmailCodeTTL)}); err != nil {
		release()
		return err
	}
	return nil
}

// cooldownKey is per account and kind; it holds no email address.
func cooldownKey(kind AccountEmailKind, userID uuid.UUID) string {
	return "mail:" + string(kind) + ":" + userID.String()
}
