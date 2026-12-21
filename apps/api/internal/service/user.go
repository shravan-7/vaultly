package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
)

var (
	// ErrUserNotFound is returned when a user (or, generically, a stored row)
	// cannot be found by its lookup key. Stores return it; services translate
	// it into domain-specific errors.
	ErrUserNotFound = errors.New("user not found")

	// ErrUserAlreadyExists is returned when attempting to create a user with an existing email.
	ErrUserAlreadyExists = errors.New("user already exists")

	// ErrInvalidCredentials is returned when login credentials are incorrect.
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrInvalidPasswordResetToken is returned when a password reset token is invalid or expired.
	ErrInvalidPasswordResetToken = errors.New("invalid or expired password reset token")

	// ErrInvalidEmailVerificationToken is returned when an email verification token is invalid or expired.
	ErrInvalidEmailVerificationToken = errors.New("invalid or expired email verification token")
)

// UserService handles business logic related to users and the cross-facet
// auth orchestrations (password reset, email verification). It depends on a
// narrow UserStore and SingleUseTokenStore, on SessionRevoker for the
// password-reset cascade that ends every session (refresh tokens and
// outstanding access tokens), and on AccountEmails to deliver the
// verification and reset links (ADR-040).
//
// Refresh-token issuance/rotation lives in RefreshTokenService, not here.
type UserService struct {
	users    UserStore
	tokens   SingleUseTokenStore
	sessions *SessionRevoker
	guard    *LoginGuard
	hasher   *password.Hasher
	tx       Transactor
	emails   *AccountEmails
	log      *zap.Logger
	// signup decides who may register (ADR-056). Nil admits everyone.
	signup *SignupPolicy
	// sso refuses a password to an account that signs in through single
	// sign-on (ADR-072). Nil: off.
	sso *SSOPolicy
}

// MethodPassword names signing in (or up) with a password, beside the
// providers' names.
const MethodPassword = "password"

// SetSSOPolicy sets the single sign-on policy (ADR-072).
func (s *UserService) SetSSOPolicy(p *SSOPolicy) {
	s.sso = p
}

// NewUserService creates a UserService over the given stores, the session
// revoker, the failed-login guard (ADR-027), and password hasher. tx runs the
// password-reset cascade atomically (see ADR-019); the hasher owns the Argon2id
// cost parameters used to hash and verify user passwords (see ADR-018). log
// receives non-fatal warnings (e.g. a verification token that could not be
// marked used after a successful verify). emails delivers verification and
// reset links.
func NewUserService(users UserStore, tokens SingleUseTokenStore, sessions *SessionRevoker, guard *LoginGuard, hasher *password.Hasher, tx Transactor, emails *AccountEmails, log *zap.Logger) *UserService {
	return &UserService{
		users:    users,
		tokens:   tokens,
		sessions: sessions,
		guard:    guard,
		hasher:   hasher,
		tx:       tx,
		emails:   emails,
		log:      log,
	}
}

// SetSignupPolicy sets who may register (ADR-056). Without one, anyone can.
func (s *UserService) SetSignupPolicy(p *SignupPolicy) {
	s.signup = p
}

// RegisterUser creates a new user account and sends its verification email.
// The signup policy must admit the email first (ADR-056).
// The password is hashed before being stored in the database. The account
// exists once this returns, so a failure to queue the email only logs: the
// user can ask for another from the app.
func (s *UserService) RegisterUser(ctx context.Context, email, plainPassword, fullName string) (User, error) {
	// Check if user already exists
	_, err := s.users.GetUserByEmail(ctx, email)
	if err == nil {
		return User{}, ErrUserAlreadyExists
	}
	if !errors.Is(err, ErrUserNotFound) {
		return User{}, err
	}

	hashedPassword, err := s.hasher.Hash(plainPassword)
	if err != nil {
		return User{}, err
	}

	var user User
	create := func(ctx context.Context) error {
		created, createErr := s.users.CreateUser(ctx, email, hashedPassword, fullName)
		user = created
		return createErr
	}
	if s.signup != nil {
		err = s.signup.Admit(ctx, email, MethodPassword, create)
	} else {
		err = create(ctx)
	}
	if err != nil {
		return User{}, err
	}
	if err := s.emails.Send(ctx, AccountEmailVerify, &user); err != nil {
		s.log.Error("failed to queue verification email after registration",
			zap.String("user_id", user.ID.String()), zap.Error(err))
	}
	return user, nil
}

// Login authenticates a user with email and password.
// Returns the user if credentials are valid, or an error otherwise.
//
// Too many attempts without a success lock the account for a while
// (LoginGuard, ADR-027). Each attempt reserves its slot atomically before the
// password is checked, so parallel guesses can't race past the limit and a
// locked account reveals nothing about the password tried. Unknown emails are
// counted and locked exactly like real ones.
func (s *UserService) Login(ctx context.Context, email, plainPassword string) (User, error) {
	if err := s.guard.Begin(ctx, email); err != nil {
		return User{}, err
	}

	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return User{}, ErrInvalidCredentials
		}
		return User{}, err
	}

	if !s.hasher.Check(plainPassword, user.PasswordHash) {
		return User{}, ErrInvalidCredentials
	}
	// Only once the password is right, so this says nothing about an
	// account to someone who doesn't know it.
	if err := s.sso.CheckSignIn(ctx, &user, MethodPassword); err != nil {
		if errors.Is(err, ErrSSORequired) && !user.TwoFactorEnabled() {
			// The password was right and no session or challenge follows:
			// don't let it count toward the lockout, which also guards
			// "Confirm it's you" (ADR-027). Not with two-factor on: as
			// below, the counter then also guards the codes, and a right
			// password mustn't reset it between guesses.
			s.guard.Succeeded(ctx, email)
		}
		return User{}, err
	}

	// With two-factor on, the password is only half a sign-in: the counter
	// is cleared when the second step succeeds (TwoFactorService.Verify).
	// Clearing it here would let someone with the password fetch fresh
	// challenges forever and guess codes without ever locking the account.
	if !user.TwoFactorEnabled() {
		s.guard.Succeeded(ctx, email)
	}
	return user, nil
}

// Re-authentication errors (Slice 2.7). Distinct from the sign-in errors:
// the caller is signed in, so these are not 401s (which the web app would
// answer by refreshing and resubmitting the password).
var (
	// ErrPasswordIncorrect: the signed-in user's password didn't match.
	ErrPasswordIncorrect = errors.New("password incorrect")
	// ErrPasswordAttemptsLocked: too many wrong passwords (the login
	// lockout, ADR-027).
	ErrPasswordAttemptsLocked = errors.New("too many wrong passwords")
	// ErrPasswordNotSet: the account has no password to check (it signed
	// up with Google, Slice 4.6). Its owner sets one first.
	ErrPasswordNotSet = errors.New("the account has no password")
)

// VerifyPassword re-checks the signed-in user's password before a sensitive
// action (ownership transfer). Attempts count toward the same lockout as
// sign-in (ADR-027): a stolen session can't guess the password here any
// faster than at the sign-in form, and a locked account is refused without
// checking.
func (s *UserService) VerifyPassword(ctx context.Context, userID uuid.UUID, plainPassword string) error {
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.HasPassword() {
		return ErrPasswordNotSet
	}
	if err := s.guard.Begin(ctx, user.Email); err != nil {
		if errors.Is(err, ErrAccountLocked) {
			return ErrPasswordAttemptsLocked
		}
		return err
	}
	if !s.hasher.Check(plainPassword, user.PasswordHash) {
		return ErrPasswordIncorrect
	}
	s.guard.Succeeded(ctx, user.Email)
	return nil
}

// BeginPasswordAttempt checks the signed-in user's password like
// VerifyPassword, counting the attempt toward the lockout, but leaves the
// count standing: the caller clears it (EndPasswordAttempt) only once the
// rest of the check, a two-factor code, has passed too (Slice 4.2). Every
// failed password-and-code attempt therefore counts.
func (s *UserService) BeginPasswordAttempt(ctx context.Context, userID uuid.UUID, plainPassword string) (string, error) {
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if !user.HasPassword() {
		return "", ErrPasswordNotSet
	}
	if err := s.guard.Begin(ctx, user.Email); err != nil {
		if errors.Is(err, ErrAccountLocked) {
			return "", ErrPasswordAttemptsLocked
		}
		return "", err
	}
	if !s.hasher.Check(plainPassword, user.PasswordHash) {
		return "", ErrPasswordIncorrect
	}
	return user.Email, nil
}

// EndPasswordAttempt clears the lockout count after a whole check passed.
func (s *UserService) EndPasswordAttempt(ctx context.Context, email string) {
	s.guard.Succeeded(ctx, email)
}

// GetUser retrieves a user by email.
func (s *UserService) GetUser(ctx context.Context, email string) (User, error) {
	return s.users.GetUserByEmail(ctx, email)
}

// GetUserByID retrieves a user by ID.
func (s *UserService) GetUserByID(ctx context.Context, userID uuid.UUID) (User, error) {
	return s.users.GetUserByID(ctx, userID)
}

// RequestPasswordReset emails a password-reset link to the account with
// this email, if there is one. It returns nil whether or not the account
// exists, and whether or not the email was sent (cooldown, queue failure), so
// the response says nothing about the address. Only a failed account lookup
// is an error (ADR-040). Latency still differs slightly (a known account
// writes a token and queues an email): the residual in SECURITY.md §3.6.
func (s *UserService) RequestPasswordReset(ctx context.Context, email string) error {
	return s.emailIfAccount(ctx, email, AccountEmailPasswordReset, func(User) bool { return true })
}

// ResetPassword validates a reset token and updates the user's password, then
// invalidates the token and revokes every active session.
//
// The password change, the reset-token invalidation, and the session revocation
// are the same class of multi-write operation ADR-017 made atomic for rotation:
// they run inside one transaction so a crash or write error between them can
// never leave a changed password with a still-valid reset token or lingering
// sessions (SECURITY.md §3.5). Today the five writes — update the password, mark
// the token used, revoke its sibling reset tokens, and (via SessionRevoker) set
// the access-token cutoff and revoke all refresh tokens — all enlist via the
// context-propagated tx, across userStore, singleUseTokenStore,
// accessTokenStore, and refreshTokenStore. A failure rolls back the whole
// cascade, including the password change. See ADR-019, ADR-024, and ADR-025.
//
// The token lookup and the (slow, memory-hard) Argon2id hash stay outside the
// transaction: they make no writes, and computing Argon2id while holding a tx
// open would needlessly pin a connection for tens of milliseconds.
func (s *UserService) ResetPassword(ctx context.Context, plainToken, newPassword string) error {
	// Hash the opaque token for lookup. A malformed token is treated the same as
	// an invalid/expired/used one — uniform handling avoids a token-format oracle.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return ErrInvalidPasswordResetToken
	}

	storedToken, err := s.tokens.GetActiveByHash(ctx, KindPasswordReset, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrInvalidPasswordResetToken
		}
		return err
	}

	hashedPassword, err := s.hasher.Hash(newPassword)
	if err != nil {
		return err
	}

	userID := storedToken.UserID

	var updated User
	txErr := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		// 1. Update the user's password.
		u, err := s.users.UpdateUserPassword(ctx, userID, hashedPassword)
		if err != nil {
			return err
		}
		updated = u

		// 2. Mark the consumed reset token used so it cannot be replayed. The
		// lookup above ran outside this transaction, so a concurrent request
		// with the same token may have spent it since: then nothing matches,
		// and the whole reset rolls back as an invalid token.
		if err := s.tokens.MarkUsed(ctx, KindPasswordReset, storedToken.ID); err != nil {
			if errors.Is(err, ErrUserNotFound) {
				return ErrInvalidPasswordResetToken
			}
			return err
		}

		// 3. Revoke this user's remaining pending reset tokens.
		if err := s.tokens.RevokeAllForUser(ctx, KindPasswordReset, storedToken.UserID); err != nil {
			return err
		}

		// 4. End every session: set the access-token cutoff (ADR-024) and
		// revoke all refresh tokens (SECURITY.md §3.5). SessionRevoker's
		// RunInTx joins this transaction (ADR-025), so neither commits without
		// the password change.
		if err := s.sessions.RevokeAllForUser(ctx, storedToken.UserID); err != nil {
			return err
		}

		return nil
	})
	if txErr != nil {
		return txErr
	}

	// Tell the owner, after the commit: if this wasn't them, the notice is
	// how they find out. The reset already happened, so a failure to queue
	// it only logs.
	if err := s.emails.Notify(ctx, AccountEmailPasswordChanged, &updated); err != nil {
		s.log.Error("failed to queue password-changed notice", zap.String("user_id", userID.String()), zap.Error(err))
	}
	return nil
}

// RequestEmailVerification emails a verification link to the account with
// this email, if it exists and isn't verified yet. Like RequestPasswordReset
// it is enumeration-safe (#44): it returns nil for unknown, verified and
// cooling-down accounts alike.
func (s *UserService) RequestEmailVerification(ctx context.Context, email string) error {
	return s.emailIfAccount(ctx, email, AccountEmailVerify, func(u User) bool { return !u.EmailVerified })
}

// ResendEmailVerification emails a fresh verification link to the signed-in
// user. Unlike the public request it reports what happened:
// ErrEmailAlreadyVerified, or *EmailCooldownError within a minute of the last
// one.
func (s *UserService) ResendEmailVerification(ctx context.Context, userID uuid.UUID) error {
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.EmailVerified {
		return ErrEmailAlreadyVerified
	}
	return s.emails.Send(ctx, AccountEmailVerify, &user)
}

// emailIfAccount sends kind to the account with email when wanted(account)
// holds. Everything after the lookup is swallowed (and logged), because a
// caller who could see it would learn the address has an account.
func (s *UserService) emailIfAccount(ctx context.Context, email string, kind AccountEmailKind, wanted func(User) bool) error {
	user, err := s.users.GetUserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !wanted(user) {
		return nil
	}
	var cooldown *EmailCooldownError
	switch err := s.emails.Send(ctx, kind, &user); {
	case errors.As(err, &cooldown):
		// Paced: the earlier email is still on its way.
	case err != nil:
		s.log.Error("failed to queue account email", zap.String("kind", string(kind)),
			zap.String("user_id", user.ID.String()), zap.Error(err))
	}
	return nil
}

// VerifyEmail validates an email verification token and marks the user's email as verified.
func (s *UserService) VerifyEmail(ctx context.Context, plainToken string) (User, error) {
	// Hash the opaque token for lookup. A malformed token is treated the same as
	// an invalid/expired/used one — uniform handling avoids a token-format oracle.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return User{}, ErrInvalidEmailVerificationToken
	}

	storedToken, err := s.tokens.GetActiveByHash(ctx, KindEmailVerification, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return User{}, ErrInvalidEmailVerificationToken
		}
		return User{}, err
	}

	// Mark the user's email as verified
	user, err := s.users.VerifyUserEmail(ctx, storedToken.UserID)
	if err != nil {
		return User{}, err
	}

	// Mark the verification token as used
	if markErr := s.tokens.MarkUsed(ctx, KindEmailVerification, storedToken.ID); markErr != nil {
		// Log warning but don't fail - email was already verified.
		s.log.Warn("failed to mark email verification token as used",
			zap.Error(markErr),
			zap.String("token_id", storedToken.ID.String()),
			zap.String("user_id", storedToken.UserID.String()))
	}

	return user, nil
}
