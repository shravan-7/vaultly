package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Email codes as a second factor (Slice 4.3, ADR-050): a 6-digit code sent
// to the account's address, for people without an authenticator app. It
// plugs into the same sign-in challenge and backup codes as TOTP (ADR-049).

// Email code limits.
const (
	// EmailCodeTTL is how long an emailed code works. A new send replaces
	// it.
	EmailCodeTTL = 10 * time.Minute
	// EmailCodeMaxFailures wrong codes in a row lock email codes for
	// EmailCodeLockout.
	EmailCodeMaxFailures = 5
	EmailCodeLockout     = 15 * time.Minute
	// EmailCodeSendsPerHour bounds the codes one account can be sent (the
	// per-account cooldown also paces them to one a minute).
	EmailCodeSendsPerHour = 5
)

// Account email carrying a code.
const AccountEmailTwoFactorCode AccountEmailKind = "two_factor_code"

// emailCodePurpose keeps a code sent for one thing from being spent on
// another: a sign-in code can't turn email codes on.
type emailCodePurpose string

const (
	emailCodeSignIn  emailCodePurpose = "signin"
	emailCodeEnable  emailCodePurpose = "enable"
	emailCodeConfirm emailCodePurpose = "confirm"
)

var (
	// ErrEmailOTPAlreadyEnabled: email codes are on already.
	ErrEmailOTPAlreadyEnabled = errors.New("email codes are already on")
	// ErrEmailOTPNotEnabled: the account doesn't use email codes.
	ErrEmailOTPNotEnabled = errors.New("email codes are off")
	// ErrEmailCodeBudget: too many codes sent this hour.
	ErrEmailCodeBudget = errors.New("too many codes sent; try again later")
	// errWrongEmailCode marks a wrong email code, so the failure is counted
	// after the transaction rolls back.
	errWrongEmailCode = fmt.Errorf("wrong email code: %w", ErrInvalidTwoFactorCode)
)

// EmailCodesLockedError: too many wrong email codes; they work again after
// Until.
type EmailCodesLockedError struct {
	Until time.Time
}

func (e *EmailCodesLockedError) Error() string {
	return "email codes locked until " + e.Until.UTC().Format(time.RFC3339)
}

// EmailCodeStore holds the codes waiting to be entered, hashed, one per
// user and purpose.
type EmailCodeStore interface {
	// Put stores code for userID and purpose, replacing any earlier one.
	Put(ctx context.Context, userID uuid.UUID, purpose, code string, ttl time.Duration) error
	// Take spends the code if it matches; false if it doesn't (or expired).
	Take(ctx context.Context, userID uuid.UUID, purpose, code string) (bool, error)
	// CountSend counts one send in the current window and returns the count.
	CountSend(ctx context.Context, userID uuid.UUID, window time.Duration) (int, error)
}

// StartEmailOTP begins turning email codes on: after the password, a code
// is emailed, and EnableEmailOTP confirms it.
func (s *TwoFactorService) StartEmailOTP(ctx context.Context, userID uuid.UUID, password string) error {
	if err := s.d.Passwords.VerifyPassword(ctx, userID, password); err != nil {
		return err
	}
	var user User
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, err := s.d.Store.Lock(ctx, userID)
		if err != nil {
			return err
		}
		if st.EmailOTPEnabled {
			return ErrEmailOTPAlreadyEnabled
		}
		user, err = s.d.Users.GetUserByID(ctx, userID)
		return err
	})
	if err != nil {
		return err
	}
	return s.sendCode(ctx, &user, emailCodeEnable)
}

// EnableEmailOTP turns email codes on with the code StartEmailOTP sent.
// When it's the first second factor, it returns the backup codes, shown
// once. Every session ends and the account is emailed, as for TOTP.
func (s *TwoFactorService) EnableEmailOTP(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	var codes []string
	var user User
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, err := s.d.Store.Lock(ctx, userID)
		if err != nil {
			return err
		}
		if st.EmailOTPEnabled {
			return ErrEmailOTPAlreadyEnabled
		}
		ok, err := s.d.EmailCodes.Take(ctx, userID, string(emailCodeEnable), normalizeEmailCode(code))
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvalidTwoFactorCode
		}
		if setErr := s.d.Store.SetEmailOTP(ctx, userID, true); setErr != nil {
			return setErr
		}
		if !st.Enabled() {
			if codes, err = s.newBackupCodes(ctx, userID); err != nil {
				return err
			}
		}
		user, err = s.d.Users.GetUserByID(ctx, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.afterChange(ctx, &user, AccountEmailTwoFactorEnabled)
	return codes, nil
}

// DisableEmailOTP turns email codes off, after the password and a code
// (from the app, by email, or a backup code). If it was the last second
// factor, the backup codes go too. Every session ends, and the account is
// emailed.
func (s *TwoFactorService) DisableEmailOTP(ctx context.Context, userID uuid.UUID, password, code string) error {
	if err := s.keepsAFactor(ctx, userID, func(u *User) bool { return u.TOTPEnabled || u.PasskeysEnabled }); err != nil {
		return err
	}
	email, err := s.d.Passwords.BeginPasswordAttempt(ctx, userID, password)
	if err != nil {
		return err
	}
	var user User
	err = s.withEmailFailures(ctx, userID, func(ctx context.Context) error {
		st, txErr := s.checkSecondFactor(ctx, userID, code, emailCodeConfirm)
		if txErr != nil {
			return txErr
		}
		if !st.EmailOTPEnabled {
			return ErrEmailOTPNotEnabled
		}
		otherStaysOn := st.TOTPEnabled || st.PasskeysEnabled
		// Again under the row lock (see DisableTOTP).
		if keepErr := s.managerKeepsAFactor(ctx, userID, otherStaysOn); keepErr != nil {
			return keepErr
		}
		if setErr := s.d.Store.SetEmailOTP(ctx, userID, false); setErr != nil {
			return setErr
		}
		if !otherStaysOn {
			if deleteErr := s.d.Store.DeleteBackupCodes(ctx, userID); deleteErr != nil {
				return deleteErr
			}
		}
		user, txErr = s.d.Users.GetUserByID(ctx, userID)
		return txErr
	})
	if err != nil {
		return err
	}
	s.d.Passwords.EndPasswordAttempt(ctx, email)
	s.afterChange(ctx, &user, AccountEmailTwoFactorDisabled)
	return nil
}

// SendSignInCode emails a code for a sign-in challenge, if the account uses
// email codes. It doesn't count as an attempt on the challenge.
func (s *TwoFactorService) SendSignInCode(ctx context.Context, token string) error {
	userID, err := s.d.Challenges.Peek(ctx, token)
	if err != nil {
		return err
	}
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return ErrMFAChallengeInvalid
	}
	if err != nil {
		return err
	}
	if !user.EmailOTPEnabled {
		return ErrEmailOTPNotEnabled
	}
	return s.sendCode(ctx, &user, emailCodeSignIn)
}

// SendConfirmCode emails a signed-in user a code to confirm a two-factor
// change (turning a method off, new backup codes).
func (s *TwoFactorService) SendConfirmCode(ctx context.Context, userID uuid.UUID) error {
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	// Email codes on, or no password and no second factor (an account made
	// with Google or GitHub, ADR-054): then this is how it confirms it's
	// you.
	if !user.EmailOTPEnabled && (user.HasPassword() || user.TwoFactorEnabled()) {
		return ErrEmailOTPNotEnabled
	}
	return s.sendCode(ctx, &user, emailCodeConfirm)
}

// sendCode stores a fresh code for purpose and emails it, paced to one a
// minute per purpose (turning codes on and then signing in elsewhere
// mustn't wait on each other) and EmailCodeSendsPerHour in all.
func (s *TwoFactorService) sendCode(ctx context.Context, user *User, purpose emailCodePurpose) error {
	return s.d.Emails.SendCode(ctx, AccountEmailTwoFactorCode, string(purpose), user, func(ctx context.Context) (string, error) {
		n, err := s.d.EmailCodes.CountSend(ctx, user.ID, time.Hour)
		if err != nil {
			return "", err
		}
		if n > EmailCodeSendsPerHour {
			return "", ErrEmailCodeBudget
		}
		code, err := randomEmailCode()
		if err != nil {
			return "", err
		}
		return code, s.d.EmailCodes.Put(ctx, user.ID, string(purpose), code, EmailCodeTTL)
	})
}

// checkEmailCode spends an email code for purpose, inside the caller's
// transaction. A wrong one is errWrongEmailCode, counted by
// withEmailFailures once the transaction has rolled back.
func (s *TwoFactorService) checkEmailCode(ctx context.Context, st *TwoFactorState, purpose emailCodePurpose, code string) error {
	if st.EmailLockedUntil != nil && st.EmailLockedUntil.After(s.d.Now()) {
		return &EmailCodesLockedError{Until: *st.EmailLockedUntil}
	}
	ok, err := s.d.EmailCodes.Take(ctx, st.UserID, string(purpose), normalizeEmailCode(code))
	if err != nil {
		return err
	}
	if !ok {
		return errWrongEmailCode
	}
	return s.d.Store.ClearEmailCodeFailures(ctx, st.UserID)
}

// withEmailFailures runs fn in a transaction. If fn fails on a wrong email
// code, the failure is counted in that same transaction, which then commits
// instead of rolling back: fn has written nothing yet (the email code is the
// first and only check that ran), and its row lock on the user makes
// parallel guesses queue up and each see the count the last one left, so
// the lock can't be overshot. The fifth failure in a row locks email codes.
func (s *TwoFactorService) withEmailFailures(ctx context.Context, userID uuid.UUID, fn func(ctx context.Context) error) error {
	var wrong error
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		fnErr := fn(ctx)
		if !errors.Is(fnErr, errWrongEmailCode) {
			return fnErr
		}
		until, recErr := s.d.Store.RecordEmailCodeFailure(ctx, userID, EmailCodeMaxFailures, EmailCodeLockout)
		if recErr != nil {
			return recErr
		}
		wrong = ErrInvalidTwoFactorCode
		if until != nil && until.After(s.d.Now()) {
			wrong = &EmailCodesLockedError{Until: *until}
		}
		return nil // commit the count
	})
	if err != nil {
		return err
	}
	return wrong
}

func randomEmailCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func normalizeEmailCode(code string) string {
	return strings.ReplaceAll(strings.TrimSpace(code), " ", "")
}
