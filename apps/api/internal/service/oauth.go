package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Sign in with Google (Slice 4.6, ADR-053). The authorization-code flow
// runs with PKCE, a state and a nonce, all kept server-side, single-use and
// short-lived; the flow is also bound to the browser that started it, so a
// callback link can't be replayed in someone else's browser (login CSRF).
// The ID token is the only thing taken from the provider: its subject is
// the identity, and nothing the provider issues is stored.

// ProviderGoogle names Google as a sign-in provider.
const ProviderGoogle = "google"

const (
	// OAuthFlowTTL is how long a started flow can be finished.
	OAuthFlowTTL = 10 * time.Minute
	// OAuthHandoffTTL is how long the web app has to collect a sign-in
	// once the callback has checked it.
	OAuthHandoffTTL = 2 * time.Minute
	// maxNextLen bounds the path a sign-in returns to.
	maxNextLen = 512
)

// Account notices for linking and unlinking Google.
const (
	AccountEmailGoogleLinked   AccountEmailKind = "google_linked"
	AccountEmailGoogleUnlinked AccountEmailKind = "google_unlinked"
)

var (
	// ErrOAuthUnavailable: Google sign-in isn't configured, or the provider
	// couldn't be reached.
	ErrOAuthUnavailable = errors.New("google sign-in is unavailable")
	// ErrOAuthFlowInvalid: the state (or hand-off code) is unknown, spent
	// or expired, or the flow was started in another browser.
	ErrOAuthFlowInvalid = errors.New("sign-in flow expired or invalid")
	// ErrOAuthCanceled: the user said no at the provider.
	ErrOAuthCanceled = errors.New("sign-in was canceled")
	// ErrOAuthFailed: the provider's answer didn't check out (the code
	// exchange or the ID token).
	ErrOAuthFailed = errors.New("the provider's answer didn't check out")
	// ErrOAuthEmailUnverified: the provider hasn't verified the email.
	ErrOAuthEmailUnverified = errors.New("the provider hasn't verified this email")
	// ErrOAuthAccountExists: an account with this email exists and isn't
	// linked. It isn't linked by email alone: its owner signs in with the
	// password and links from Settings.
	ErrOAuthAccountExists = errors.New("an account with this email already exists")
	// ErrOAuthIdentityTaken: the identity is linked to another account.
	ErrOAuthIdentityTaken = errors.New("this identity is linked to another account")
	// ErrOAuthAlreadyLinked: the account already links this provider.
	ErrOAuthAlreadyLinked = errors.New("already linked")
	// ErrOAuthNotLinked: the account doesn't link this provider.
	ErrOAuthNotLinked = errors.New("not linked")
	// ErrOAuthLastSignInMethod: unlinking would leave no way to sign in.
	ErrOAuthLastSignInMethod = errors.New("this is the account's only way to sign in")
)

// OAuthIdentity is who the provider says signed in, from a checked ID
// token.
type OAuthIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

// OAuthProvider runs the provider's side of the flow. AuthCodeURL builds
// the authorization URL (PKCE S256 from verifier); Exchange redeems the code
// with the verifier and returns the ID token's identity once its signature,
// issuer, audience, expiry and nonce check out.
type OAuthProvider interface {
	AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error)
	Exchange(ctx context.Context, code, verifier, nonce string) (OAuthIdentity, error)
}

// OAuthMode is what a flow is for.
type OAuthMode string

// Flow modes.
const (
	OAuthModeSignIn OAuthMode = "signin"
	OAuthModeLink   OAuthMode = "link"
)

// OAuthFlow is a started flow, kept server-side under its state.
type OAuthFlow struct {
	Mode OAuthMode `json:"m"`
	// UserID is who's linking (link mode).
	UserID   uuid.UUID `json:"u,omitempty"`
	Verifier string    `json:"v"`
	Nonce    string    `json:"n"`
	// Binding is the hash of the browser's binding cookie.
	Binding string `json:"b"`
	// Next is where the web app goes after signing in (sign-in mode).
	Next string `json:"x,omitempty"`
}

// OAuthHandoff is a checked sign-in waiting for the web app to collect it.
type OAuthHandoff struct {
	UserID  uuid.UUID `json:"u"`
	Binding string    `json:"b"`
}

// OAuthFlows keeps flows and hand-offs. Take and Redeem are single-use:
// only one caller gets a flow or hand-off, and a missing, spent or expired
// one is ErrOAuthFlowInvalid.
type OAuthFlows interface {
	Begin(ctx context.Context, state string, flow *OAuthFlow, ttl time.Duration) error
	Take(ctx context.Context, state string) (OAuthFlow, error)
	Hand(ctx context.Context, code string, handoff OAuthHandoff, ttl time.Duration) error
	Redeem(ctx context.Context, code string) (OAuthHandoff, error)
}

// OAuthAccount is a linked identity.
type OAuthAccount struct {
	UserID    uuid.UUID
	Provider  string
	Email     string
	CreatedAt time.Time
}

// OAuthAccountStore keeps linked identities.
type OAuthAccountStore interface {
	// GetOAuthAccount returns the active account's link for an identity, or
	// ErrUserNotFound.
	GetOAuthAccount(ctx context.Context, provider, subject string) (OAuthAccount, error)
	ListOAuthAccounts(ctx context.Context, userID uuid.UUID) ([]OAuthAccount, error)
	// CreateOAuthAccount links an identity: ErrOAuthIdentityTaken if it's
	// linked already, ErrOAuthAlreadyLinked if the account links the
	// provider already.
	CreateOAuthAccount(ctx context.Context, userID uuid.UUID, provider, subject, email string) error
	// DeleteOAuthAccount unlinks; false if there was nothing to unlink.
	DeleteOAuthAccount(ctx context.Context, userID uuid.UUID, provider string) (bool, error)
	// CreateOAuthUser creates a verified account with no password, or
	// ErrUserAlreadyExists.
	CreateOAuthUser(ctx context.Context, email, fullName string) (User, error)
	// LockUserSignIn locks the account's row and reports whether it has a
	// password.
	LockUserSignIn(ctx context.Context, userID uuid.UUID) (bool, error)
}

// OAuthDeps are an OAuthService's collaborators. A nil Provider means
// Google sign-in isn't configured.
type OAuthDeps struct {
	Provider OAuthProvider
	Flows    OAuthFlows
	Accounts OAuthAccountStore
	Users    UserStore
	Tx       Transactor
	Emails   *AccountEmails
	Log      *zap.Logger
}

// OAuthService runs Google sign-in, linking and unlinking.
type OAuthService struct {
	d OAuthDeps
}

// NewOAuthService returns an OAuthService.
func NewOAuthService(d *OAuthDeps) *OAuthService {
	return &OAuthService{d: *d}
}

// Enabled reports whether Google sign-in is configured.
func (s *OAuthService) Enabled() bool { return s.d.Provider != nil }

// StartSignIn starts a sign-in (or sign-up) for the browser holding
// binding, returning the provider's authorization URL. next is where the
// web app goes afterwards; anything but a same-site path is dropped.
func (s *OAuthService) StartSignIn(ctx context.Context, binding, next string) (string, error) {
	return s.start(ctx, &OAuthFlow{Mode: OAuthModeSignIn, Next: SafeNextPath(next)}, binding)
}

// StartLink starts linking Google to a signed-in account.
func (s *OAuthService) StartLink(ctx context.Context, userID uuid.UUID, binding string) (string, error) {
	if !s.Enabled() {
		return "", ErrOAuthUnavailable
	}
	accounts, err := s.d.Accounts.ListOAuthAccounts(ctx, userID)
	if err != nil {
		return "", err
	}
	for i := range accounts {
		if accounts[i].Provider == ProviderGoogle {
			return "", ErrOAuthAlreadyLinked
		}
	}
	return s.start(ctx, &OAuthFlow{Mode: OAuthModeLink, UserID: userID}, binding)
}

func (s *OAuthService) start(ctx context.Context, flow *OAuthFlow, binding string) (string, error) {
	if !s.Enabled() {
		return "", ErrOAuthUnavailable
	}
	if binding == "" {
		return "", ErrOAuthFlowInvalid
	}
	state, err := RandomToken()
	if err != nil {
		return "", err
	}
	if flow.Nonce, err = RandomToken(); err != nil {
		return "", err
	}
	if flow.Verifier, err = RandomToken(); err != nil {
		return "", err
	}
	flow.Binding = bindingHash(binding)
	authURL, err := s.d.Provider.AuthCodeURL(ctx, state, flow.Nonce, flow.Verifier)
	if err != nil {
		s.d.Log.Warn("google sign-in: provider unavailable", zap.Error(err))
		return "", ErrOAuthUnavailable
	}
	if err := s.d.Flows.Begin(ctx, state, flow, OAuthFlowTTL); err != nil {
		return "", err
	}
	return authURL, nil
}

// OAuthCallback is what the provider sent back to the callback.
type OAuthCallback struct {
	State string
	Code  string
	// ProviderError is the provider's error parameter ("access_denied" when
	// the user said no).
	ProviderError string
	// Binding is the browser's binding cookie.
	Binding string
}

// OAuthOutcome is where a finished callback leads. Mode is set whenever
// the flow was found, even on error, so the caller knows which page shows
// the error.
type OAuthOutcome struct {
	Mode OAuthMode
	// Handoff is the single-use code the web app redeems for the sign-in
	// (sign-in mode).
	Handoff string
	Next    string
}

// Callback finishes a flow: the state must be live and started in this
// browser; the code is exchanged and the ID token checked. A sign-in hands
// off to the web app (Complete); a link is made here.
func (s *OAuthService) Callback(ctx context.Context, cb *OAuthCallback) (OAuthOutcome, error) {
	if !s.Enabled() {
		return OAuthOutcome{}, ErrOAuthUnavailable
	}
	if cb.State == "" {
		return OAuthOutcome{}, ErrOAuthFlowInvalid
	}
	flow, err := s.d.Flows.Take(ctx, cb.State)
	if err != nil {
		return OAuthOutcome{}, err
	}
	out := OAuthOutcome{Mode: flow.Mode}
	if cbErr := checkCallback(&flow, cb); cbErr != nil {
		return out, cbErr
	}
	identity, err := s.d.Provider.Exchange(ctx, cb.Code, flow.Verifier, flow.Nonce)
	if err != nil {
		s.d.Log.Warn("google sign-in: exchange or ID token rejected", zap.Error(err))
		return out, ErrOAuthFailed
	}
	if !identity.EmailVerified || identity.Email == "" {
		return out, ErrOAuthEmailUnverified
	}

	if flow.Mode == OAuthModeLink {
		return out, s.link(ctx, flow.UserID, &identity)
	}
	user, err := s.signInUser(ctx, &identity)
	if err != nil {
		return out, err
	}
	code, err := RandomToken()
	if err != nil {
		return out, err
	}
	if err := s.d.Flows.Hand(ctx, code, OAuthHandoff{UserID: user.ID, Binding: flow.Binding}, OAuthHandoffTTL); err != nil {
		return out, err
	}
	out.Handoff = code
	out.Next = flow.Next
	return out, nil
}

// checkCallback checks the callback belongs to flow's browser and carries
// a code.
func checkCallback(flow *OAuthFlow, cb *OAuthCallback) error {
	switch {
	case !sameBinding(flow.Binding, cb.Binding):
		return ErrOAuthFlowInvalid
	case cb.ProviderError == "access_denied":
		return ErrOAuthCanceled
	case cb.ProviderError != "" || cb.Code == "":
		return ErrOAuthFailed
	default:
		return nil
	}
}

// signInUser finds (or, for a new email, creates) the account an identity
// signs in to. An existing account is never linked by email alone.
func (s *OAuthService) signInUser(ctx context.Context, identity *OAuthIdentity) (User, error) {
	linked, err := s.d.Accounts.GetOAuthAccount(ctx, ProviderGoogle, identity.Subject)
	if err == nil {
		return s.d.Users.GetUserByID(ctx, linked.UserID)
	}
	if !errors.Is(err, ErrUserNotFound) {
		return User{}, err
	}
	switch _, lookupErr := s.d.Users.GetUserByEmail(ctx, identity.Email); {
	case lookupErr == nil:
		return User{}, ErrOAuthAccountExists
	case !errors.Is(lookupErr, ErrUserNotFound):
		return User{}, lookupErr
	}

	var user User
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		created, createErr := s.d.Accounts.CreateOAuthUser(ctx, identity.Email, strings.TrimSpace(identity.Name))
		if createErr != nil {
			return createErr
		}
		user = created
		return s.d.Accounts.CreateOAuthAccount(ctx, created.ID, ProviderGoogle, identity.Subject, identity.Email)
	})
	switch {
	case errors.Is(err, ErrUserAlreadyExists):
		// Someone registered the address a moment ago (or the same identity
		// signed up twice at once, and the other attempt made the account:
		// signing in again finds the link).
		return User{}, ErrOAuthAccountExists
	case errors.Is(err, ErrOAuthIdentityTaken):
		// The same identity signed up twice at once: the other won.
		return User{}, ErrOAuthFlowInvalid
	case err != nil:
		return User{}, err
	}
	return user, nil
}

// link links identity to userID's account, and tells its owner.
func (s *OAuthService) link(ctx context.Context, userID uuid.UUID, identity *OAuthIdentity) error {
	switch existing, err := s.d.Accounts.GetOAuthAccount(ctx, ProviderGoogle, identity.Subject); {
	case err == nil && existing.UserID == userID:
		return ErrOAuthAlreadyLinked
	case err == nil:
		return ErrOAuthIdentityTaken
	case !errors.Is(err, ErrUserNotFound):
		return err
	}
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.d.Accounts.CreateOAuthAccount(ctx, userID, ProviderGoogle, identity.Subject, identity.Email); err != nil {
		return err
	}
	s.notify(ctx, AccountEmailGoogleLinked, &user)
	return nil
}

// Complete redeems a hand-off from the callback, in the browser that
// started the flow, and returns the user to sign in. Two-factor still
// applies: the caller asks for the second step as after a password.
func (s *OAuthService) Complete(ctx context.Context, code, binding string) (User, error) {
	if code == "" {
		return User{}, ErrOAuthFlowInvalid
	}
	handoff, err := s.d.Flows.Redeem(ctx, code)
	if err != nil {
		return User{}, err
	}
	if !sameBinding(handoff.Binding, binding) {
		return User{}, ErrOAuthFlowInvalid
	}
	user, err := s.d.Users.GetUserByID(ctx, handoff.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return User{}, ErrOAuthFlowInvalid
	}
	return user, err
}

// SignInMethods is how an account can sign in.
type SignInMethods struct {
	HasPassword bool
	Accounts    []OAuthAccount
}

// SignInMethods lists the account's password (whether it has one) and
// linked identities.
func (s *OAuthService) SignInMethods(ctx context.Context, userID uuid.UUID) (SignInMethods, error) {
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return SignInMethods{}, err
	}
	accounts, err := s.d.Accounts.ListOAuthAccounts(ctx, userID)
	if err != nil {
		return SignInMethods{}, err
	}
	return SignInMethods{HasPassword: user.HasPassword(), Accounts: accounts}, nil
}

// Unlink removes the account's link to provider. It's refused when it
// would leave no way in: an account without a password keeps its link
// until it sets one. The account's row is locked, so two unlinks (or an
// unlink and a future password removal) can't race past the check.
func (s *OAuthService) Unlink(ctx context.Context, userID uuid.UUID, provider string) error {
	if provider != ProviderGoogle {
		return ErrOAuthNotLinked
	}
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		hasPassword, err := s.d.Accounts.LockUserSignIn(ctx, userID)
		if err != nil {
			return err
		}
		if !hasPassword {
			return ErrOAuthLastSignInMethod
		}
		removed, err := s.d.Accounts.DeleteOAuthAccount(ctx, userID, provider)
		if err != nil {
			return err
		}
		if !removed {
			return ErrOAuthNotLinked
		}
		return nil
	})
	if err != nil {
		return err
	}
	if user, getErr := s.d.Users.GetUserByID(ctx, userID); getErr == nil {
		s.notify(ctx, AccountEmailGoogleUnlinked, &user)
	}
	return nil
}

// notify queues a notice; the change already happened, so a failure only
// logs.
func (s *OAuthService) notify(ctx context.Context, kind AccountEmailKind, user *User) {
	if s.d.Emails == nil {
		return
	}
	if err := s.d.Emails.Notify(ctx, kind, user); err != nil {
		s.d.Log.Error("failed to queue sign-in method notice", zap.String("kind", string(kind)),
			zap.String("user_id", user.ID.String()), zap.Error(err))
	}
}

// SafeNextPath returns next if it's a path on this site ("/invite?..."),
// else "". Protocol-relative ("//host") and backslash forms are refused,
// since browsers read them as another host.
func SafeNextPath(next string) string {
	if len(next) > maxNextLen || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.ContainsAny(next, "\\\r\n\t") {
		return ""
	}
	return next
}

// RandomToken returns 256 random bits, base64url-encoded: states, nonces,
// PKCE verifiers (43 characters, within RFC 7636's 43–128), hand-off codes
// and browser bindings.
func RandomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func bindingHash(binding string) string {
	sum := sha256.Sum256([]byte("vaultly/oauth-binding/v1:" + binding))
	return hex.EncodeToString(sum[:])
}

// sameBinding reports whether the browser's binding cookie is the one the
// flow was started with.
func sameBinding(storedHash, binding string) bool {
	if storedHash == "" || binding == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(storedHash), []byte(bindingHash(binding))) == 1
}
