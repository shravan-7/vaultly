package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Re-verification for sensitive actions (Slice 4.4, ADR-051). Someone who
// walks up to an open session must prove again that they're the account's
// owner before deleting a workspace, handing it over or exporting its
// records. The proof is the password, or for an account with two-factor
// on, a code; it marks this session (its refresh-token family) for
// ReverifyWindow.

// ReverifyWindow is how long one re-verification lasts.
const ReverifyWindow = 10 * time.Minute

var (
	// ErrReverificationRequired: the session hasn't re-verified recently.
	ErrReverificationRequired = errors.New("re-verification required")
	// ErrReverifyCodeRequired: the account has two-factor on, so a code
	// is needed, not the password.
	ErrReverifyCodeRequired = errors.New("enter a two-factor code")
	// ErrReverifyPasswordRequired: the account has no second factor, so
	// the password is needed.
	ErrReverifyPasswordRequired = errors.New("enter your password")
)

// ReverifyMarks remembers which sessions re-verified, until the mark
// expires.
type ReverifyMarks interface {
	Mark(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error
	IsMarked(ctx context.Context, sessionID uuid.UUID) (bool, error)
}

// SessionFamilies resolves the refresh token an access token was issued
// with to its session. *RefreshTokenService satisfies it.
type SessionFamilies interface {
	SessionFamily(ctx context.Context, userID, refreshTokenID uuid.UUID) (uuid.UUID, error)
}

// ReverifyProof checks the password or a code. *TwoFactorService
// satisfies it.
type ReverifyProof interface {
	CheckReverify(ctx context.Context, userID uuid.UUID, password, code string) error
}

// ReverifyService marks sessions as recently verified and answers whether
// they are.
type ReverifyService struct {
	sessions SessionFamilies
	marks    ReverifyMarks
	proof    ReverifyProof
}

// NewReverifyService returns a ReverifyService.
func NewReverifyService(sessions SessionFamilies, marks ReverifyMarks, proof ReverifyProof) *ReverifyService {
	return &ReverifyService{sessions: sessions, marks: marks, proof: proof}
}

// Reverify checks the proof and marks the session the access token belongs
// to. refreshTokenID is the token's rti claim; a token without one (or
// with someone else's) has no session to mark.
func (s *ReverifyService) Reverify(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID, password, code string) error {
	if refreshTokenID == nil {
		return ErrSessionUnknown
	}
	family, err := s.sessions.SessionFamily(ctx, userID, *refreshTokenID)
	if err != nil {
		return err
	}
	if err := s.proof.CheckReverify(ctx, userID, password, code); err != nil {
		return err
	}
	return s.marks.Mark(ctx, family, ReverifyWindow)
}

// Recent reports whether the session re-verified within ReverifyWindow.
func (s *ReverifyService) Recent(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) (bool, error) {
	if refreshTokenID == nil {
		return false, nil
	}
	family, err := s.sessions.SessionFamily(ctx, userID, *refreshTokenID)
	if errors.Is(err, ErrSessionUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return s.marks.IsMarked(ctx, family)
}

// CheckReverify checks the proof for re-verification (ADR-051): a code
// when two-factor is on (from the app, by email, or a backup code), else
// the password, or for an account without one an emailed code (ADR-054). Wrong answers count toward the account's lockout, like a
// sign-in (ADR-027).
func (s *TwoFactorService) CheckReverify(ctx context.Context, userID uuid.UUID, password, code string) error {
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.TwoFactorEnabled() {
		// Signed up with Google or GitHub and no password yet (Slices
		// 4.6, 4.7): a code emailed to the account's address. Signing in at
		// the provider again wouldn't do: the browser is usually still
		// signed in there, so it would ask nothing of whoever sits here.
		if !user.HasPassword() {
			if code == "" {
				return ErrReverifyCodeRequired
			}
			return s.checkPasswordlessCode(ctx, &user, code)
		}
		if password == "" {
			return ErrReverifyPasswordRequired
		}
		email, beginErr := s.d.Passwords.BeginPasswordAttempt(ctx, userID, password)
		if beginErr != nil {
			return beginErr
		}
		s.d.Passwords.EndPasswordAttempt(ctx, email)
		return nil
	}
	if code == "" {
		return ErrReverifyCodeRequired
	}
	if guardErr := s.d.Guard.Begin(ctx, user.Email); guardErr != nil {
		return guardErr
	}
	if checkErr := s.withEmailFailures(ctx, userID, func(ctx context.Context) error {
		_, factorErr := s.checkSecondFactor(ctx, userID, code, emailCodeConfirm)
		return factorErr
	}); checkErr != nil {
		return checkErr
	}
	s.d.Guard.Succeeded(ctx, user.Email)
	return nil
}

// checkPasswordlessCode checks an emailed confirmation code for an account
// that has neither a password nor a second factor (ADR-054). Wrong codes
// count toward the email-code lockout and the sign-in lockout, as they do
// for two-factor accounts.
func (s *TwoFactorService) checkPasswordlessCode(ctx context.Context, user *User, code string) error {
	if err := s.d.Guard.Begin(ctx, user.Email); err != nil {
		return err
	}
	if err := s.withEmailFailures(ctx, user.ID, func(ctx context.Context) error {
		st, err := s.d.Store.Lock(ctx, user.ID)
		if err != nil {
			return err
		}
		return s.checkEmailCode(ctx, &st, emailCodeConfirm, code)
	}); err != nil {
		return err
	}
	s.d.Guard.Succeeded(ctx, user.Email)
	return nil
}
