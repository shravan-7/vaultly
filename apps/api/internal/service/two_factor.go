package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"go.uber.org/zap"
)

// Two-factor authentication (Slice 4.2, ADR-049): an authenticator app
// (TOTP) as a second step at sign-in, with single-use backup codes.

// TOTP parameters: the authenticator defaults every app supports.
const (
	totpIssuer = "Vaultly"
	totpPeriod = 30 // seconds
	totpDigits = otp.DigitsSix
	// totpSkew accepts the step before and after the current one, for
	// clocks that drift.
	totpSkew = 1
)

// Backup codes and sign-in challenges.
const (
	BackupCodeCount = 10
	// MFAChallengeTTL is how long the second step can wait after the
	// password.
	MFAChallengeTTL = 5 * time.Minute
	// MFAChallengeAttempts is how many codes one challenge accepts.
	MFAChallengeAttempts = 5
)

var (
	// ErrInvalidTwoFactorCode: the code (or backup code) is wrong, or was
	// already used.
	ErrInvalidTwoFactorCode = errors.New("invalid two-factor code")
	// ErrMFAChallengeInvalid: the sign-in challenge is unknown, expired,
	// spent, or out of attempts. Sign in again.
	ErrMFAChallengeInvalid = errors.New("sign-in challenge expired")
	// ErrTOTPNotPending: enable was called with no setup in progress.
	ErrTOTPNotPending = errors.New("no authenticator setup in progress")
	// ErrTOTPAlreadyEnabled: setup or enable on an account that has it on.
	ErrTOTPAlreadyEnabled = errors.New("two-factor authentication is already on")
	// ErrTOTPNotEnabled: disable or regenerate on an account without it.
	ErrTOTPNotEnabled = errors.New("two-factor authentication is off")
)

// Account notices for turning two-factor on and off.
const (
	AccountEmailTwoFactorEnabled  AccountEmailKind = "two_factor_enabled"
	AccountEmailTwoFactorDisabled AccountEmailKind = "two_factor_disabled"
)

// TwoFactorState is a user's second-factor state, as stored.
type TwoFactorState struct {
	UserID         uuid.UUID
	Email          string
	TOTPEnabled    bool
	TOTPSecretEnc  string // "" when none
	TOTPPendingEnc string // "" when no setup is in progress
	TOTPLastStep   *int64
	// Email codes (Slice 4.3), and until when wrong ones locked them.
	EmailOTPEnabled  bool
	EmailLockedUntil *time.Time
	// PasskeysEnabled: the account has a passkey (Slice 12.2).
	PasskeysEnabled bool
	PasswordHash    string // "" when none
	SessionsEndedAt time.Time
}

func (st *TwoFactorState) sessionBasis() SessionBasis {
	return SessionBasis{PasswordHash: st.PasswordHash, SessionsEndedAt: st.SessionsEndedAt}
}

// Enabled reports whether any second factor is on.
func (st *TwoFactorState) Enabled() bool {
	return st.TOTPEnabled || st.EmailOTPEnabled || st.PasskeysEnabled
}

// TwoFactorStore persists second-factor state. Every method enlists in the
// caller's transaction.
type TwoFactorStore interface {
	// Lock returns the user's state, locked, or ErrUserNotFound.
	Lock(ctx context.Context, userID uuid.UUID) (TwoFactorState, error)
	SetPending(ctx context.Context, userID uuid.UUID, secretEnc string) error
	// Enable promotes the pending secret, spending step; false if there was
	// no pending secret or TOTP was already on.
	Enable(ctx context.Context, userID uuid.UUID, step int64) (bool, error)
	Disable(ctx context.Context, userID uuid.UUID) error
	// SpendStep accepts step only if it's later than every step accepted
	// before; false otherwise.
	SpendStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error)
	// ReplaceBackupCodes deletes the user's codes and stores these hashes.
	ReplaceBackupCodes(ctx context.Context, userID uuid.UUID, hashes []string) error
	DeleteBackupCodes(ctx context.Context, userID uuid.UUID) error
	CountBackupCodes(ctx context.Context, userID uuid.UUID) (int, error)
	// SpendBackupCode deletes the user's code with this hash; false if none.
	SpendBackupCode(ctx context.Context, userID uuid.UUID, hash string) (bool, error)

	// SetEmailOTP turns email codes on or off (Slice 4.3), clearing the
	// failure count.
	SetEmailOTP(ctx context.Context, userID uuid.UUID, enabled bool) error
	// RecordEmailCodeFailure counts a wrong email code; at maxFailures in a
	// row email codes lock for lockout, and the lock's end is returned.
	RecordEmailCodeFailure(ctx context.Context, userID uuid.UUID, maxFailures int, lockout time.Duration) (*time.Time, error)
	ClearEmailCodeFailures(ctx context.Context, userID uuid.UUID) error
}

// MFAChallenge is a sign-in that has passed its first step.
type MFAChallenge struct {
	UserID uuid.UUID
	// Mark is the SessionBasis the first step had: once the password changes,
	// or every session is ended, the challenge is worth nothing.
	Mark string
	// ByPassword: the first step was the password, not Google, GitHub or
	// single sign-on.
	ByPassword bool
}

// still returns ErrMFAChallengeInvalid if what the first step relied on has
// changed since. now is the account's, read under its lock.
func (c *MFAChallenge) still(now SessionBasis) error {
	if now.mark() != c.Mark {
		return ErrMFAChallengeInvalid
	}
	return nil
}

// passwordMark tells one password from the next. It's a hash of the stored
// hash, whose salt is random, so it says nothing about the password.
func passwordMark(passwordHash string) string {
	sum := sha256.Sum256([]byte("vaultly/password-mark:" + passwordHash))
	return hex.EncodeToString(sum[:])
}

// MFAChallenges holds the sign-in challenges between the password and the
// second step. Tokens are stored hashed.
type MFAChallenges interface {
	// Create starts a challenge and returns its token.
	Create(ctx context.Context, c MFAChallenge, ttl time.Duration) (string, error)
	// Attempt counts one attempt on the challenge and returns it and the
	// attempt number, or ErrMFAChallengeInvalid.
	Attempt(ctx context.Context, token string) (MFAChallenge, int, error)
	// Consume ends the challenge; true only for the call that ended it.
	Consume(ctx context.Context, token string) (bool, error)
	// Peek returns the challenge without counting an attempt, or
	// ErrMFAChallengeInvalid.
	Peek(ctx context.Context, token string) (MFAChallenge, error)
}

// SecretSealer encrypts small secrets under the master key, bound to their
// purpose. *crypto.KeyRing satisfies it.
type SecretSealer interface {
	Seal(plaintext, associatedData []byte) (string, error)
	Open(encoded string, associatedData []byte) ([]byte, error)
}

// TwoFactorPasswords checks the password for two-factor changes.
// *UserService satisfies it. Begin/End leave the lockout count standing
// until the code has passed too, so wrong codes count (ADR-027, ADR-049).
type TwoFactorPasswords interface {
	PasswordVerifier
	BeginPasswordAttempt(ctx context.Context, userID uuid.UUID, plainPassword string) (string, error)
	EndPasswordAttempt(ctx context.Context, email string)
}

// ManagerRoles reports whether a user is an owner or admin of any live
// workspace. The membership store satisfies it.
type ManagerRoles interface {
	HoldsManagerRole(ctx context.Context, userID uuid.UUID) (bool, error)
}

// ErrTwoFactorRequiredForRole: owners and admins must keep a second factor
// (Slice 4.5, ADR-052).
var ErrTwoFactorRequiredForRole = errors.New("owners and admins must keep two-factor authentication on")

// TwoFactorDeps are TwoFactorService's collaborators.
type TwoFactorDeps struct {
	Store      TwoFactorStore
	Users      UserStore
	Passwords  TwoFactorPasswords
	Sealer     SecretSealer
	Challenges MFAChallenges
	EmailCodes EmailCodeStore
	Guard      *LoginGuard
	Sessions   *SessionRevoker
	Emails     *AccountEmails
	// Managers says whether someone is an owner or admin anywhere: they
	// can't turn off their last second factor (Slice 4.5).
	Managers ManagerRoles
	Tx       Transactor
	Log      *zap.Logger
	Now      func() time.Time
}

// TwoFactorService manages the second factor and checks it at sign-in.
type TwoFactorService struct {
	d TwoFactorDeps
}

// NewTwoFactorService returns a TwoFactorService.
func NewTwoFactorService(d *TwoFactorDeps) *TwoFactorService {
	deps := *d
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Log == nil {
		deps.Log = zap.NewNop()
	}
	return &TwoFactorService{d: deps}
}

// TwoFactorStatus is what Settings shows.
type TwoFactorStatus struct {
	TOTPEnabled     bool
	EmailEnabled    bool
	PasskeysEnabled bool
	BackupCodesLeft int
}

// TOTPSetup is a secret waiting to be confirmed.
type TOTPSetup struct {
	Secret string // base32, for typing in
	URI    string // otpauth://, for the QR code
}

// totpAAD binds a sealed TOTP secret to its purpose and owner.
func totpAAD(userID uuid.UUID) []byte { return []byte("vaultly/totp/v1/" + userID.String()) }

// Status reports the user's second-factor state.
func (s *TwoFactorService) Status(ctx context.Context, userID uuid.UUID) (TwoFactorStatus, error) {
	var out TwoFactorStatus
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, err := s.d.Store.Lock(ctx, userID)
		if err != nil {
			return err
		}
		out.TOTPEnabled, out.EmailEnabled, out.PasskeysEnabled = st.TOTPEnabled, st.EmailOTPEnabled, st.PasskeysEnabled
		if st.Enabled() {
			out.BackupCodesLeft, err = s.d.Store.CountBackupCodes(ctx, userID)
		}
		return err
	})
	return out, err
}

// SetupTOTP starts setting up an authenticator: after the password, a new
// secret is kept pending (replacing any earlier pending one) until a code
// confirms it. A working authenticator is never disturbed.
func (s *TwoFactorService) SetupTOTP(ctx context.Context, userID uuid.UUID, password string) (TOTPSetup, error) {
	if err := s.d.Passwords.VerifyPassword(ctx, userID, password); err != nil {
		return TOTPSetup{}, err
	}
	var setup TOTPSetup
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, err := s.d.Store.Lock(ctx, userID)
		if err != nil {
			return err
		}
		if st.TOTPEnabled {
			return ErrTOTPAlreadyEnabled
		}
		key, err := totp.Generate(totp.GenerateOpts{
			Issuer: totpIssuer, AccountName: st.Email, Period: totpPeriod, Digits: totpDigits, Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			return err
		}
		sealed, err := s.d.Sealer.Seal([]byte(key.Secret()), totpAAD(userID))
		if err != nil {
			return err
		}
		setup = TOTPSetup{Secret: key.Secret(), URI: key.URL()}
		return s.d.Store.SetPending(ctx, userID, sealed)
	})
	return setup, err
}

// EnableTOTP confirms the pending secret with a code from the authenticator
// and turns it on. When it's the first second factor, it returns the backup
// codes, shown once (with another factor already on, the existing ones stay).
// Every session ends (the caller issues a fresh one for this client), and
// the account is emailed.
func (s *TwoFactorService) EnableTOTP(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	var codes []string
	var user User
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, err := s.d.Store.Lock(ctx, userID)
		if err != nil {
			return err
		}
		if st.TOTPEnabled {
			return ErrTOTPAlreadyEnabled
		}
		if st.TOTPPendingEnc == "" {
			return ErrTOTPNotPending
		}
		step, ok, err := s.matchTOTP(userID, st.TOTPPendingEnc, code)
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvalidTwoFactorCode
		}
		enabled, err := s.d.Store.Enable(ctx, userID, step)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrTOTPNotPending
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

// DisableTOTP turns the authenticator off, after the password and a code
// (or a backup code). If it was the last second factor, the backup codes
// are deleted. Every session ends, and the account is emailed.
func (s *TwoFactorService) DisableTOTP(ctx context.Context, userID uuid.UUID, password, code string) error {
	if err := s.keepsAFactor(ctx, userID, func(u *User) bool { return u.EmailOTPEnabled || u.PasskeysEnabled }); err != nil {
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
		if !st.TOTPEnabled {
			return ErrTOTPNotEnabled
		}
		otherStaysOn := st.EmailOTPEnabled || st.PasskeysEnabled
		// Again under the row lock checkSecondFactor took: a concurrent
		// disable of the other factor can't slip past the early check.
		if keepErr := s.managerKeepsAFactor(ctx, userID, otherStaysOn); keepErr != nil {
			return keepErr
		}
		if disableErr := s.d.Store.Disable(ctx, userID); disableErr != nil {
			return disableErr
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

// keepsAFactor refuses to turn off the last second factor of someone who
// owns or administers a workspace (Slice 4.5, ADR-052). remaining says
// whether another factor stays on. It runs before the password and code,
// so a refusal spends neither.
func (s *TwoFactorService) keepsAFactor(ctx context.Context, userID uuid.UUID, remaining func(*User) bool) error {
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	return s.managerKeepsAFactor(ctx, userID, remaining(&user))
}

// managerKeepsAFactor refuses when no other factor stays on and the user
// owns or administers a workspace.
func (s *TwoFactorService) managerKeepsAFactor(ctx context.Context, userID uuid.UUID, otherStaysOn bool) error {
	if otherStaysOn || s.d.Managers == nil {
		return nil
	}
	manager, err := s.d.Managers.HoldsManagerRole(ctx, userID)
	if err != nil {
		return err
	}
	if manager {
		return ErrTwoFactorRequiredForRole
	}
	return nil
}

// beginConfirm checks the password, if the account has one, and counts the
// attempt toward the lockout until EndPasswordAttempt.
func (s *TwoFactorService) beginConfirm(ctx context.Context, userID uuid.UUID, password string) (email string, err error) {
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if user.HasPassword() {
		if password == "" {
			return "", ErrReverifyPasswordRequired
		}
		return s.d.Passwords.BeginPasswordAttempt(ctx, userID, password)
	}
	err = s.d.Guard.Begin(ctx, user.Email)
	if errors.Is(err, ErrAccountLocked) {
		err = ErrPasswordAttemptsLocked
	}
	return user.Email, err
}

// RegenerateBackupCodes replaces the backup codes, after the password and a
// code. An account with no password (made with Google or GitHub, its second
// factor a passkey) confirms with the code alone. The old codes stop working.
func (s *TwoFactorService) RegenerateBackupCodes(ctx context.Context, userID uuid.UUID, password, code string) ([]string, error) {
	email, err := s.beginConfirm(ctx, userID, password)
	if err != nil {
		return nil, err
	}
	var codes []string
	err = s.withEmailFailures(ctx, userID, func(ctx context.Context) error {
		if _, checkErr := s.checkSecondFactor(ctx, userID, code, emailCodeConfirm); checkErr != nil {
			return checkErr
		}
		var genErr error
		codes, genErr = s.newBackupCodes(ctx, userID)
		return genErr
	})
	if err != nil {
		return nil, err
	}
	s.d.Passwords.EndPasswordAttempt(ctx, email)
	return codes, nil
}

// Challenge starts the second step of a sign-in for a user with two-factor
// on. user is as the first step read it, so the challenge is bound to the
// password that was checked, even if it has changed since.
func (s *TwoFactorService) Challenge(ctx context.Context, user *User, byPassword bool) (string, error) {
	return s.d.Challenges.Create(ctx, MFAChallenge{
		UserID: user.ID, Mark: user.sessionBasis().mark(), ByPassword: byPassword,
	}, MFAChallengeTTL)
}

// Verify completes a sign-in challenge with an authenticator code or a
// backup code and returns the user to sign in. A challenge allows
// MFAChallengeAttempts codes and works once. Wrong codes count toward the
// account's sign-in lockout (ADR-027), which the password step leaves
// standing for two-factor accounts (UserService.Login): only a whole
// sign-in clears it, so fetching fresh challenges doesn't buy more guesses.
func (s *TwoFactorService) Verify(ctx context.Context, token, code string) (User, error) {
	return s.completeChallenge(ctx, token, func(ctx context.Context, c *MFAChallenge) error {
		return s.withEmailFailures(ctx, c.UserID, func(ctx context.Context) error {
			st, err := s.checkSecondFactor(ctx, c.UserID, code, emailCodeSignIn)
			if err != nil {
				return err
			}
			return c.still(st.sessionBasis()) // else what was spent is rolled back
		})
	})
}

// challenged returns whose sign-in token is, without counting an attempt, or
// ErrMFAChallengeInvalid.
func (s *TwoFactorService) challenged(ctx context.Context, token string) (User, error) {
	c, err := s.d.Challenges.Peek(ctx, token)
	if err != nil {
		return User{}, err
	}
	user, err := s.d.Users.GetUserByID(ctx, c.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return User{}, ErrMFAChallengeInvalid
	}
	if err != nil {
		return User{}, err
	}
	return user, c.still(user.sessionBasis())
}

// completeChallenge runs check, a code's (Verify) or a passkey's (Slice
// 12.2), as one attempt on a sign-in challenge. check must refuse a challenge that
// isn't still good, with the account locked.
func (s *TwoFactorService) completeChallenge(ctx context.Context, token string, check func(ctx context.Context, c *MFAChallenge) error) (User, error) {
	challenge, attempt, err := s.d.Challenges.Attempt(ctx, token)
	if err != nil {
		return User{}, err
	}
	if attempt > MFAChallengeAttempts {
		if _, consumeErr := s.d.Challenges.Consume(ctx, token); consumeErr != nil {
			s.d.Log.Warn("two-factor: end spent challenge", zap.Error(consumeErr))
		}
		return User{}, ErrMFAChallengeInvalid
	}
	user, err := s.d.Users.GetUserByID(ctx, challenge.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return User{}, ErrMFAChallengeInvalid
	}
	if err != nil {
		return User{}, err
	}
	// Before it counts toward the lockout: leftovers of the old password
	// mustn't lock out whoever changed it.
	if oldErr := challenge.still(user.sessionBasis()); oldErr != nil {
		return User{}, oldErr
	}
	if guardErr := s.d.Guard.Begin(ctx, user.Email); guardErr != nil {
		return User{}, guardErr
	}
	if checkErr := check(ctx, &challenge); checkErr != nil {
		return User{}, checkErr
	}
	// The challenge works once, even if two correct codes race.
	consumed, err := s.d.Challenges.Consume(ctx, token)
	if err != nil {
		return User{}, err
	}
	if !consumed {
		return User{}, ErrMFAChallengeInvalid
	}
	s.d.Guard.Succeeded(ctx, user.Email)
	return user, nil
}

// checkSecondFactor accepts, inside the caller's transaction, a backup
// code (spending it), an authenticator code (spending its step), an email
// code for purpose (spending it), or to confirm a change, what a passkey
// check gave (spending it). Email codes are tried when the authenticator
// didn't match. It requires a second factor to be on, and returns the state
// it locked.
func (s *TwoFactorService) checkSecondFactor(ctx context.Context, userID uuid.UUID, code string, purpose emailCodePurpose) (TwoFactorState, error) {
	st, err := s.d.Store.Lock(ctx, userID)
	if err != nil {
		return st, err
	}
	if !st.Enabled() {
		return st, ErrTOTPNotEnabled
	}
	err = s.spendFactor(ctx, &st, code, purpose)
	return st, err
}

// spendFactor is checkSecondFactor with the account locked.
func (s *TwoFactorService) spendFactor(ctx context.Context, st *TwoFactorState, code string, purpose emailCodePurpose) error {
	if purpose == emailCodeConfirm && strings.HasPrefix(code, passkeyProofPrefix) {
		return s.spendPasskeyProof(ctx, st, code)
	}
	if normalized := normalizeBackupCode(code); len(normalized) == backupCodeLen {
		spent, spendErr := s.d.Store.SpendBackupCode(ctx, st.UserID, hashBackupCode(normalized))
		if spendErr != nil {
			return spendErr
		}
		if !spent {
			return ErrInvalidTwoFactorCode
		}
		return nil
	}
	if st.TOTPEnabled {
		step, ok, matchErr := s.matchTOTP(st.UserID, st.TOTPSecretEnc, code)
		if matchErr != nil {
			return matchErr
		}
		if ok {
			spent, spendErr := s.d.Store.SpendStep(ctx, st.UserID, step)
			if spendErr != nil {
				return spendErr
			}
			if !spent {
				return ErrInvalidTwoFactorCode // a replay of an accepted code
			}
			return nil
		}
	}
	if st.EmailOTPEnabled {
		return s.checkEmailCode(ctx, st, purpose, code)
	}
	return ErrInvalidTwoFactorCode
}

// matchTOTP checks code against the sealed secret at the current step and
// its neighbors, returning the matching step.
func (s *TwoFactorService) matchTOTP(userID uuid.UUID, sealed, code string) (step int64, ok bool, err error) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != int(totpDigits) {
		return 0, false, nil
	}
	secret, err := s.d.Sealer.Open(sealed, totpAAD(userID))
	if err != nil {
		return 0, false, err
	}
	now := s.d.Now()
	current := now.Unix() / totpPeriod
	for skew := int64(-totpSkew); skew <= totpSkew; skew++ {
		candidate := current + skew
		want, genErr := totp.GenerateCodeCustom(string(secret), time.Unix(candidate*totpPeriod, 0), totp.ValidateOpts{
			Period: totpPeriod, Digits: totpDigits, Algorithm: otp.AlgorithmSHA1,
		})
		if genErr != nil {
			return 0, false, genErr
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return candidate, true, nil
		}
	}
	return 0, false, nil
}

// afterChange ends every session and emails the account, after two-factor
// was turned on or off. Failures are logged: the change itself stands.
func (s *TwoFactorService) afterChange(ctx context.Context, user *User, notice AccountEmailKind) {
	if err := s.d.Sessions.RevokeAllForUser(ctx, user.ID); err != nil {
		s.d.Log.Error("two-factor: end sessions", zap.Error(err))
	}
	if err := s.d.Emails.Notify(ctx, notice, user); err != nil {
		s.d.Log.Warn("two-factor: queue notice", zap.String("kind", string(notice)), zap.Error(err))
	}
}

// Backup codes: 16 characters from a 32-letter alphabet (80 bits), shown as
// four groups of four.
const (
	backupCodeLen      = 16
	backupCodeAlphabet = "0123456789abcdefghjkmnpqrstvwxyz" // Crockford: no i, l, o, u
)

// newBackupCodes replaces the user's backup codes with fresh ones and
// returns them for showing once.
func (s *TwoFactorService) newBackupCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	codes := make([]string, BackupCodeCount)
	hashes := make([]string, BackupCodeCount)
	for i := range codes {
		raw, err := randomBackupCode()
		if err != nil {
			return nil, err
		}
		hashes[i] = hashBackupCode(raw)
		codes[i] = raw[0:4] + "-" + raw[4:8] + "-" + raw[8:12] + "-" + raw[12:16]
	}
	return codes, s.d.Store.ReplaceBackupCodes(ctx, userID, hashes)
}

func randomBackupCode() (string, error) {
	buf := make([]byte, backupCodeLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, backupCodeLen)
	for i, b := range buf {
		// 256 is a multiple of 32: no modulo bias.
		out[i] = backupCodeAlphabet[int(b)%32]
	}
	return string(out), nil
}

// normalizeBackupCode drops separators and case, so "ABCD-efgh ..." works.
func normalizeBackupCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(code) {
		if r != '-' && r != ' ' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hashBackupCode(normalized string) string {
	sum := sha256.Sum256([]byte("vaultly/backup-code/v1:" + normalized))
	return hex.EncodeToString(sum[:])
}
