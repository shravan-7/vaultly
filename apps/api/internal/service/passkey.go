package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Passkeys (Slice 12.2, ADR-082): a key pair on the person's device or in
// their password manager, which signs only for this site, so there is
// nothing to phish. One is a sign-in by itself, since the device also checks
// a PIN, a fingerprint or a face, and it's a second step after a password.

// MethodPasskey names signing in with a passkey alone, beside MethodPassword
// and the providers.
const MethodPasskey = "passkey"

const (
	// MaxPasskeys is how many one account may have.
	MaxPasskeys = 20
	// MaxPasskeyName is in characters.
	MaxPasskeyName = 64
	// passkeyCeremonyTTL is how long the browser's prompt may stay open.
	passkeyCeremonyTTL = 5 * time.Minute
	// passkeyProofTTL is how long a confirmation waits to be spent: the web
	// app spends it at once.
	passkeyProofTTL = 2 * time.Minute
	// passkeyProofPrefix tells a passkey's proof from the other codes, which
	// have no underscore.
	passkeyProofPrefix                 = "pk_"
	passkeyProofPurpose                = "passkey"
	defaultPasskeyName                 = "Passkey"
	passkeyRegister     passkeyPurpose = "register"
	passkeySignIn       passkeyPurpose = "signin"
	passkeySecondStep   passkeyPurpose = "second-step"
	passkeyConfirm      passkeyPurpose = "confirm"
)

// AccountEmailPasskeyAdded and AccountEmailPasskeyRemoved tell the account's
// owner.
const (
	AccountEmailPasskeyAdded   AccountEmailKind = "passkey_added"
	AccountEmailPasskeyRemoved AccountEmailKind = "passkey_removed"
)

var (
	// ErrPasskeysUnavailable: browsers offer passkeys only to a site with a
	// name, not an IP address.
	ErrPasskeysUnavailable = errors.New("passkeys need APP_WEB_URL to have a host name")
	// ErrPasskeyInvalid: the answer doesn't check out: a wrong signature, an
	// unknown or removed passkey, another site's, or no PIN or biometric where
	// one is needed. One error, so it says nothing about which.
	ErrPasskeyInvalid = errors.New("the passkey wasn't accepted")
	// ErrPasskeyNeedsPassword: a right answer, but the password changed since
	// this passkey was last used with it.
	ErrPasskeyNeedsPassword = errors.New("the passkey needs the new password first")
	// ErrPasskeyCeremonyExpired: unknown, expired or used already.
	ErrPasskeyCeremonyExpired = errors.New("the passkey prompt has expired")
	// ErrPasskeyExists: that authenticator's passkey is registered already.
	ErrPasskeyExists = errors.New("this passkey is registered already")
	// ErrPasskeyNotFound: the account has no such passkey.
	ErrPasskeyNotFound = errors.New("passkey not found")
	// ErrPasskeyLimit: MaxPasskeys reached.
	ErrPasskeyLimit = errors.New("too many passkeys")
	// ErrPasskeyName: empty or too long.
	ErrPasskeyName = errors.New("invalid passkey name")
)

// Passkey is a registered credential.
type Passkey struct {
	ID             uuid.UUID
	Name           string
	CredentialID   []byte
	PublicKey      []byte
	AAGUID         []byte
	Transports     []string
	SignCount      uint32
	BackupEligible bool
	BackedUp       bool // synced between the person's devices
	NeedsPassword  bool // the password changed since: not a sign-in or a confirmation alone
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

// PasskeyStore persists passkeys, in the caller's transaction.
type PasskeyStore interface {
	List(ctx context.Context, userID uuid.UUID) ([]Passkey, error)
	// Create returns ErrPasskeyExists for a credential that's registered, to
	// anyone. It and Delete keep the account's PasskeysEnabled right, so the
	// user must be locked (TwoFactorStore.Lock).
	Create(ctx context.Context, userID uuid.UUID, p *Passkey) (uuid.UUID, error)
	Used(ctx context.Context, id uuid.UUID, signCount uint32, backedUp bool) error
	// Release lets a passkey sign in alone again.
	Release(ctx context.Context, id uuid.UUID) error
	Rename(ctx context.Context, userID, id uuid.UUID, name string) (bool, error)
	Delete(ctx context.Context, userID, id uuid.UUID) (bool, error)
}

type passkeyPurpose string

// PasskeyCeremony is what the server remembers between offering a challenge
// and checking the answer.
type PasskeyCeremony struct {
	Purpose passkeyPurpose       `json:"purpose"`
	UserID  uuid.UUID            `json:"userId"` // Nil for a sign-in: the passkey says who
	Session webauthn.SessionData `json:"session"`
	// Mark is the passwordMark a registration began with.
	Mark string `json:"mark,omitempty"`
}

// PasskeyCeremonies keeps ceremonies until they're answered, once.
type PasskeyCeremonies interface {
	Begin(ctx context.Context, token string, c *PasskeyCeremony, ttl time.Duration) error
	// Take returns the ceremony and forgets it, or
	// ErrPasskeyCeremonyExpired.
	Take(ctx context.Context, token string) (PasskeyCeremony, error)
}

// PasskeyPrompt is what the browser needs: the options for
// navigator.credentials, and the token to answer with.
type PasskeyPrompt struct {
	Token   string
	Options any
}

// PasskeyDeps are PasskeyService's collaborators.
type PasskeyDeps struct {
	// WebURL is the web app's origin (APP_WEB_URL). Its host is what passkeys
	// are bound to: under another, none of them work.
	WebURL     string
	Store      PasskeyStore
	Ceremonies PasskeyCeremonies
	TwoFactor  *TwoFactorService
	SSO        *SSOPolicy
	Log        *zap.Logger
}

// PasskeyService registers passkeys and checks them.
type PasskeyService struct {
	d  PasskeyDeps
	tf *TwoFactorService
	wa *webauthn.WebAuthn // nil when unavailable
}

// NewPasskeyService returns a PasskeyService. On a site browsers don't offer
// passkeys to, Available is false and the rest is ErrPasskeysUnavailable.
func NewPasskeyService(d *PasskeyDeps) (*PasskeyService, error) {
	s := &PasskeyService{d: *d, tf: d.TwoFactor}
	if s.d.Log == nil {
		s.d.Log = zap.NewNop()
	}
	u, err := url.Parse(d.WebURL)
	if err != nil {
		return nil, fmt.Errorf("passkeys: APP_WEB_URL: %w", err)
	}
	if u.Hostname() == "" || net.ParseIP(u.Hostname()) != nil {
		return s, nil
	}
	s.wa, err = webauthn.New(&webauthn.Config{
		RPID: strings.ToLower(u.Hostname()), RPDisplayName: totpIssuer, RPOrigins: []string{strings.TrimRight(d.WebURL, "/")},
	})
	if err != nil {
		return nil, fmt.Errorf("passkeys: %w", err)
	}
	return s, nil
}

// Available reports whether browsers can use passkeys on this instance.
func (s *PasskeyService) Available() bool { return s.wa != nil }

// passkeyUser is an account as the library sees one. Its handle, which the
// authenticator keeps, is the account's id: nothing personal.
type passkeyUser struct {
	id           uuid.UUID
	email        string
	passwordHash string
	passkeys     []Passkey
}

func (u *passkeyUser) WebAuthnID() []byte          { return u.id[:] }
func (u *passkeyUser) WebAuthnName() string        { return u.email }
func (u *passkeyUser) WebAuthnDisplayName() string { return u.email }

func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	out := make([]webauthn.Credential, len(u.passkeys))
	for i := range u.passkeys {
		p := &u.passkeys[i]
		transports := make([]protocol.AuthenticatorTransport, len(p.Transports))
		for j, t := range p.Transports {
			transports[j] = protocol.AuthenticatorTransport(t)
		}
		out[i] = webauthn.Credential{
			ID: p.CredentialID, PublicKey: p.PublicKey, Transport: transports,
			// Every passkey here was registered with a PIN or biometric.
			Flags:         webauthn.CredentialFlags{UserPresent: true, UserVerified: true, BackupEligible: p.BackupEligible, BackupState: p.BackedUp},
			Authenticator: webauthn.Authenticator{AAGUID: p.AAGUID, SignCount: p.SignCount},
		}
	}
	return out
}

// begin keeps the ceremony and returns the browser's prompt.
func (s *PasskeyService) begin(ctx context.Context, c *PasskeyCeremony, options any) (PasskeyPrompt, error) {
	token, err := RandomToken()
	if err != nil {
		return PasskeyPrompt{}, err
	}
	err = s.d.Ceremonies.Begin(ctx, token, c, passkeyCeremonyTTL)
	return PasskeyPrompt{Token: token, Options: options}, err
}

// take ends the ceremony, which must be this person's and for this purpose:
// an answer to one prompt can't be used for another.
func (s *PasskeyService) take(ctx context.Context, token string, purpose passkeyPurpose, userID uuid.UUID) (*PasskeyCeremony, error) {
	c, err := s.d.Ceremonies.Take(ctx, token)
	if err != nil {
		return nil, err
	}
	if c.Purpose != purpose || c.UserID != userID {
		return nil, ErrPasskeyCeremonyExpired
	}
	return &c, nil
}

// List returns the account's passkeys, oldest first.
func (s *PasskeyService) List(ctx context.Context, userID uuid.UUID) ([]Passkey, error) {
	return s.d.Store.List(ctx, userID)
}

// user loads the account and its passkeys.
func (s *PasskeyService) user(ctx context.Context, userID uuid.UUID) (*passkeyUser, error) {
	u, err := s.tf.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	keys, err := s.d.Store.List(ctx, userID)
	return &passkeyUser{id: userID, email: u.Email, passwordHash: u.PasswordHash, passkeys: keys}, err
}

// BeginRegistration offers to make a passkey. The route needs a recent
// re-verification (ADR-051): a passkey signs in by itself, so whoever holds
// an open session, or only the password, mustn't be able to add one.
func (s *PasskeyService) BeginRegistration(ctx context.Context, userID uuid.UUID) (PasskeyPrompt, error) {
	if !s.Available() {
		return PasskeyPrompt{}, ErrPasskeysUnavailable
	}
	u, err := s.user(ctx, userID)
	if err != nil {
		return PasskeyPrompt{}, err
	}
	if len(u.passkeys) >= MaxPasskeys {
		return PasskeyPrompt{}, ErrPasskeyLimit
	}
	// Resident, so it can sign in with no email typed, and with a PIN or
	// biometric, so it counts as two factors.
	options, session, err := s.wa.BeginRegistration(u,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		webauthn.WithExclusions(webauthn.Credentials(u.WebAuthnCredentials()).CredentialDescriptors()))
	if err != nil {
		return PasskeyPrompt{}, fmt.Errorf("begin passkey registration: %w", err)
	}
	return s.begin(ctx, &PasskeyCeremony{
		Purpose: passkeyRegister, UserID: userID, Session: *session, Mark: passwordMark(u.passwordHash),
	}, options.Response)
}

// FinishRegistration keeps the passkey the browser made. As for the other
// factors, the first one brings backup codes, every session ends (the caller
// issues a fresh one for this client), and the account is emailed.
func (s *PasskeyService) FinishRegistration(ctx context.Context, userID uuid.UUID, token, name string, credential []byte) ([]string, error) {
	if !s.Available() {
		return nil, ErrPasskeysUnavailable
	}
	name, err := passkeyName(name)
	if err != nil {
		return nil, err
	}
	ceremony, err := s.take(ctx, token, passkeyRegister, userID)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return nil, s.refuse("registration", err)
	}
	made, err := s.wa.CreateCredential(&passkeyUser{id: userID}, ceremony.Session, parsed)
	if err != nil {
		return nil, s.refuse("registration", err)
	}
	codes, user, err := s.keep(ctx, userID, ceremony.Mark, newPasskey(name, made))
	if err != nil {
		return nil, err
	}
	s.tf.afterChange(ctx, &user, AccountEmailPasskeyAdded)
	return codes, nil
}

// keep adds a passkey, with backup codes if it's the first second factor. If
// the password has changed since password was marked, it doesn't: whoever
// changed it held the passkeys there were (HoldPasskeys), and this one would
// slip past.
func (s *PasskeyService) keep(ctx context.Context, userID uuid.UUID, password string, p *Passkey) (codes []string, user User, err error) {
	err = s.tf.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, txErr := s.tf.d.Store.Lock(ctx, userID)
		if txErr != nil {
			return txErr
		}
		if passwordMark(st.PasswordHash) != password {
			return ErrPasskeyCeremonyExpired
		}
		existing, txErr := s.d.Store.List(ctx, userID)
		if txErr != nil {
			return txErr
		}
		if len(existing) >= MaxPasskeys {
			return ErrPasskeyLimit
		}
		if _, txErr = s.d.Store.Create(ctx, userID, p); txErr != nil {
			return txErr
		}
		if !st.Enabled() {
			if codes, txErr = s.tf.newBackupCodes(ctx, userID); txErr != nil {
				return txErr
			}
		}
		user, txErr = s.tf.d.Users.GetUserByID(ctx, userID)
		return txErr
	})
	return codes, user, err
}

func newPasskey(name string, c *webauthn.Credential) *Passkey {
	transports := make([]string, len(c.Transport))
	for i, t := range c.Transport {
		transports[i] = string(t)
	}
	return &Passkey{
		Name: name, CredentialID: c.ID, PublicKey: c.PublicKey, AAGUID: c.Authenticator.AAGUID, Transports: transports,
		SignCount: c.Authenticator.SignCount, BackupEligible: c.Flags.BackupEligible, BackedUp: c.Flags.BackupState,
	}
}

func passkeyName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return defaultPasskeyName, nil
	}
	if len([]rune(name)) > MaxPasskeyName || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", ErrPasskeyName
	}
	return name, nil
}

// Rename changes what the person calls a passkey.
func (s *PasskeyService) Rename(ctx context.Context, userID, id uuid.UUID, name string) error {
	if strings.TrimSpace(name) == "" {
		return ErrPasskeyName
	}
	name, err := passkeyName(name)
	if err != nil {
		return err
	}
	ok, err := s.d.Store.Rename(ctx, userID, id, name)
	if err == nil && !ok {
		return ErrPasskeyNotFound
	}
	return err
}

// Remove forgets a passkey. The route needs a recent re-verification. An
// owner or admin keeps at least one second factor (ADR-052); when the last
// one goes, so do the backup codes. Every session ends: the passkey may be
// on a device that was lost.
func (s *PasskeyService) Remove(ctx context.Context, userID, id uuid.UUID) error {
	var user User
	err := s.tf.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		st, err := s.tf.d.Store.Lock(ctx, userID)
		if err != nil {
			return err
		}
		ok, err := s.d.Store.Delete(ctx, userID, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrPasskeyNotFound
		}
		left, err := s.d.Store.List(ctx, userID)
		if err != nil {
			return err
		}
		otherStaysOn := st.TOTPEnabled || st.EmailOTPEnabled || len(left) > 0
		if keepErr := s.tf.managerKeepsAFactor(ctx, userID, otherStaysOn); keepErr != nil {
			return keepErr
		}
		if !otherStaysOn {
			if delErr := s.tf.d.Store.DeleteBackupCodes(ctx, userID); delErr != nil {
				return delErr
			}
		}
		user, err = s.tf.d.Users.GetUserByID(ctx, userID)
		return err
	})
	if err != nil {
		return err
	}
	s.tf.afterChange(ctx, &user, AccountEmailPasskeyRemoved)
	return nil
}

// BeginSignIn offers a sign-in with any passkey for this site. It takes no
// email, so it says nothing about who has an account.
func (s *PasskeyService) BeginSignIn(ctx context.Context) (PasskeyPrompt, error) {
	if !s.Available() {
		return PasskeyPrompt{}, ErrPasskeysUnavailable
	}
	options, session, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return PasskeyPrompt{}, fmt.Errorf("begin passkey sign-in: %w", err)
	}
	return s.begin(ctx, &PasskeyCeremony{Purpose: passkeySignIn, Session: *session}, options.Response)
}

// FinishSignIn returns the person whose passkey answered. It's a whole
// sign-in: having the device and passing its PIN or biometric are two
// factors, so no second step follows. The lockout isn't asked (ADR-027):
// it stops guessing, a passkey can't be guessed, and so a stranger who locks
// someone's password can't keep them out. Single sign-on, where required,
// refuses it as it does a password (ADR-072).
func (s *PasskeyService) FinishSignIn(ctx context.Context, token string, credential []byte) (User, error) {
	if !s.Available() {
		return User{}, ErrPasskeysUnavailable
	}
	ceremony, err := s.take(ctx, token, passkeySignIn, uuid.Nil)
	if err != nil {
		return User{}, err
	}
	userID, err := s.check(ctx, passkeyUse{purpose: passkeySignIn}, &ceremony.Session, credential)
	held := errors.Is(err, ErrPasskeyNeedsPassword)
	if err != nil && !held {
		return User{}, err
	}
	user, err := s.tf.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	// Before the password is asked for: single sign-on would refuse that too.
	if err := s.d.SSO.CheckSignIn(ctx, &user, MethodPasskey); err != nil {
		return User{}, err
	}
	if held {
		return User{}, ErrPasskeyNeedsPassword
	}
	s.tf.d.Guard.Succeeded(ctx, user.Email)
	return user, nil
}

// beginFor offers a check with one of the account's own passkeys.
func (s *PasskeyService) beginFor(ctx context.Context, purpose passkeyPurpose, userID uuid.UUID, uv protocol.UserVerificationRequirement) (PasskeyPrompt, error) {
	if !s.Available() {
		return PasskeyPrompt{}, ErrPasskeysUnavailable
	}
	u, err := s.user(ctx, userID)
	if err != nil {
		return PasskeyPrompt{}, err
	}
	if len(u.passkeys) == 0 {
		return PasskeyPrompt{}, ErrPasskeyNotFound
	}
	options, session, err := s.wa.BeginLogin(u, webauthn.WithUserVerification(uv))
	if err != nil {
		return PasskeyPrompt{}, fmt.Errorf("begin passkey check: %w", err)
	}
	return s.begin(ctx, &PasskeyCeremony{Purpose: purpose, UserID: userID, Session: *session}, options.Response)
}

// BeginSecondStep offers a passkey as the second step of a sign-in. Having
// it is enough here: the password was the other factor.
func (s *PasskeyService) BeginSecondStep(ctx context.Context, mfaToken string) (PasskeyPrompt, error) {
	user, err := s.tf.challenged(ctx, mfaToken)
	if err != nil {
		return PasskeyPrompt{}, err
	}
	return s.beginFor(ctx, passkeySecondStep, user.ID, protocol.VerificationPreferred)
}

// FinishSecondStep completes the sign-in challenge, as Verify does with a
// code: it counts as an attempt, and the challenge works once.
func (s *PasskeyService) FinishSecondStep(ctx context.Context, mfaToken, token string, credential []byte) (User, error) {
	if !s.Available() {
		return User{}, ErrPasskeysUnavailable
	}
	return s.tf.completeChallenge(ctx, mfaToken, func(ctx context.Context, c *MFAChallenge) error {
		ceremony, err := s.take(ctx, token, passkeySecondStep, c.UserID)
		if err != nil {
			return err
		}
		_, err = s.check(ctx, passkeyUse{purpose: passkeySecondStep, userID: c.UserID, challenge: c}, &ceremony.Session, credential)
		return err
	})
}

// BeginConfirm offers a passkey to a signed-in person to confirm it's them.
// It asks for the PIN or biometric: whoever sits at an unlocked laptop has
// the passkey on it.
func (s *PasskeyService) BeginConfirm(ctx context.Context, userID uuid.UUID) (PasskeyPrompt, error) {
	return s.beginFor(ctx, passkeyConfirm, userID, protocol.VerificationRequired)
}

// FinishConfirm returns a proof that works once, for two minutes, wherever
// this account confirms with a code: re-verification (ADR-051), turning a
// factor off, new backup codes.
func (s *PasskeyService) FinishConfirm(ctx context.Context, userID uuid.UUID, token string, credential []byte) (string, error) {
	if !s.Available() {
		return "", ErrPasskeysUnavailable
	}
	ceremony, err := s.take(ctx, token, passkeyConfirm, userID)
	if err != nil {
		return "", err
	}
	if _, err = s.check(ctx, passkeyUse{purpose: passkeyConfirm, userID: userID}, &ceremony.Session, credential); err != nil {
		return "", err
	}
	random, err := RandomToken()
	if err != nil {
		return "", err
	}
	proof := passkeyProofPrefix + random
	return proof, s.tf.d.EmailCodes.Put(ctx, userID, passkeyProofPurpose, proof, passkeyProofTTL)
}

// spendPasskeyProof accepts what FinishConfirm gave out.
func (s *TwoFactorService) spendPasskeyProof(ctx context.Context, st *TwoFactorState, proof string) error {
	if !st.PasskeysEnabled {
		return ErrInvalidTwoFactorCode
	}
	ok, err := s.d.EmailCodes.Take(ctx, st.UserID, passkeyProofPurpose, proof)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidTwoFactorCode
	}
	return nil
}

// passkeyUse is what a passkey is being checked for.
type passkeyUse struct {
	purpose   passkeyPurpose
	userID    uuid.UUID     // Nil for a sign-in: the passkey says who
	challenge *MFAChallenge // the sign-in it's the second step of
}

// check verifies the browser's answer against the ceremony and records the
// passkey's use. It returns whose passkey it is.
func (s *PasskeyService) check(ctx context.Context, use passkeyUse, session *webauthn.SessionData, credential []byte) (uuid.UUID, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return uuid.Nil, s.refuse("check", err)
	}
	discover, userID := use.purpose == passkeySignIn, use.userID
	if discover {
		if userID, err = uuid.FromBytes(parsed.Response.UserHandle); err != nil {
			return uuid.Nil, s.refuse("check", err)
		}
	}
	err = s.tf.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		use.userID = userID
		return s.checkLocked(ctx, &use, session, parsed)
	})
	if errors.Is(err, ErrUserNotFound) {
		return uuid.Nil, ErrPasskeyInvalid
	}
	return userID, err
}

// checkLocked is check's part in a transaction, with the account locked.
func (s *PasskeyService) checkLocked(ctx context.Context, use *passkeyUse, session *webauthn.SessionData, parsed *protocol.ParsedCredentialAssertionData) error {
	// Locked, so that two answers see each other's use counter.
	st, lockErr := s.tf.d.Store.Lock(ctx, use.userID)
	if lockErr != nil {
		return lockErr
	}
	if use.challenge != nil {
		if oldErr := use.challenge.still(st.sessionBasis()); oldErr != nil {
			return oldErr
		}
	}
	keys, listErr := s.d.Store.List(ctx, use.userID)
	if listErr != nil {
		return listErr
	}
	u := &passkeyUser{id: use.userID, passkeys: keys}
	var used *webauthn.Credential
	var checkErr error
	if use.purpose == passkeySignIn {
		used, checkErr = s.wa.ValidateDiscoverableLogin(func(_, _ []byte) (webauthn.User, error) { return u, nil }, *session, parsed)
	} else {
		used, checkErr = s.wa.ValidateLogin(u, *session, parsed)
	}
	if checkErr != nil {
		return s.refuse("check", checkErr)
	}
	if used.Authenticator.CloneWarning {
		s.d.Log.Warn("passkey: refused: its use counter went back, so there may be a copy of it", zap.String("user_id", use.userID.String()))
		return ErrPasskeyInvalid
	}
	for i := range keys {
		if bytes.Equal(keys[i].CredentialID, used.ID) {
			if holdErr := s.passwordFirst(ctx, use, &keys[i]); holdErr != nil {
				return holdErr
			}
			return s.d.Store.Used(ctx, keys[i].ID, used.Authenticator.SignCount, used.Flags.BackupState)
		}
	}
	return ErrPasskeyInvalid
}

// passwordFirst keeps a passkey that someone with the old password may have
// added from outliving it: it signs in alone, and confirms it's them, again
// once it has been the second step after the new password. Confirming would let
// it add a passkey that isn't held. After Google, GitHub or single sign-on it
// passes as the second step, but proves no password.
func (s *PasskeyService) passwordFirst(ctx context.Context, use *passkeyUse, p *Passkey) error {
	switch {
	case !p.NeedsPassword:
		return nil
	case use.purpose == passkeySignIn, use.purpose == passkeyConfirm:
		return ErrPasskeyNeedsPassword
	case use.challenge != nil && use.challenge.ByPassword:
		return s.d.Store.Release(ctx, p.ID)
	}
	return nil
}

// refuse logs why, for the operator, and returns the one error people get.
func (s *PasskeyService) refuse(what string, err error) error {
	detail := err.Error()
	var pe *protocol.Error
	if errors.As(err, &pe) && pe.DevInfo != "" {
		detail += ": " + pe.DevInfo
	}
	s.d.Log.Info("passkey refused", zap.String("during", what), zap.String("detail", detail))
	return ErrPasskeyInvalid
}
