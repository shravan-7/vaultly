package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Active sessions (Slice 7.3, ADR-063). A session is a refresh-token family
// (ADR-051): one sign-in, however many times it has refreshed since. The
// owner sees each one and can sign any of them out; a sign-in from a
// browser the account hasn't used before is emailed to them.

// ErrSessionNotFound: no live session of the caller's has that id.
var ErrSessionNotFound = errors.New("session not found")

// ActiveSession is one live session as its owner sees it.
type ActiveSession struct {
	ID         uuid.UUID // the family id
	StartedAt  time.Time
	LastUsedAt time.Time // its latest refresh
	IPAddress  string
	UserAgent  string
	Current    bool // the session asking
}

// SessionListStore is the persistence for listing and ending sessions and
// remembering browsers.
type SessionListStore interface {
	ListSessions(ctx context.Context, userID uuid.UUID) ([]ActiveSession, error)
	// SignOutSession ends one live session of the user's; false if they
	// have no live session with that id.
	SignOutSession(ctx context.Context, userID, familyID uuid.UUID) (bool, error)
	// SignOutOtherSessions ends every live session but keep; it returns
	// how many it ended.
	SignOutOtherSessions(ctx context.Context, userID, keep uuid.UUID) (int, error)
	// HasOtherDevice reports whether the user has signed in from any
	// browser but deviceHash.
	HasOtherDevice(ctx context.Context, userID uuid.UUID, deviceHash string) (bool, error)
	// TouchDevice records a sign-in from deviceHash; true the first time.
	TouchDevice(ctx context.Context, userID uuid.UUID, deviceHash string) (bool, error)
	// SetNotifyNewSignIn turns the new-browser email on or off.
	SetNotifyNewSignIn(ctx context.Context, userID uuid.UUID, on bool) (User, error)
}

// SignInNotice is what the new-browser email says.
type SignInNotice struct {
	Browser   string
	IPAddress string
	At        time.Time
}

// SessionListService lists and ends the caller's sessions and notices new
// browsers.
type SessionListService struct {
	store    SessionListStore
	families SessionFamilies
	emails   *AccountEmails
	tx       Transactor
	log      *zap.Logger
	now      func() time.Time
	live     LivePublisher
}

// NewSessionListService returns a SessionListService. families resolves
// the session the caller's access token belongs to; tx holds a sign-out's
// lock and its marking together.
func NewSessionListService(store SessionListStore, families SessionFamilies, emails *AccountEmails, tx Transactor, log *zap.Logger) *SessionListService {
	return &SessionListService{store: store, families: families, emails: emails, tx: tx, log: log, now: time.Now}
}

// WithLive ends the live streams of the sessions signed out (Slice 10.5).
func (s *SessionListService) WithLive(p LivePublisher) *SessionListService {
	s.live = p
	return s
}

// List returns the user's live sessions, newest use first, marking the one
// refreshTokenID (the caller's rti) belongs to.
func (s *SessionListService) List(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) ([]ActiveSession, error) {
	sessions, err := s.store.ListSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	current, err := s.current(ctx, userID, refreshTokenID)
	if err != nil {
		return nil, err
	}
	for i := range sessions {
		sessions[i].Current = sessions[i].ID == current
	}
	return sessions, nil
}

// SignOut ends one of the user's sessions. Its refresh token stops working
// and so, at once, do its access tokens (ADR-024).
func (s *SessionListService) SignOut(ctx context.Context, userID, sessionID uuid.UUID) error {
	var ok bool
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var signErr error
		ok, signErr = s.store.SignOutSession(ctx, userID, sessionID)
		return signErr
	})
	if err != nil {
		return err
	}
	if !ok {
		return ErrSessionNotFound
	}
	endStreams(ctx, s.live, userID)
	return nil
}

// SignOutOthers ends every session of the user's but the caller's.
func (s *SessionListService) SignOutOthers(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) (int, error) {
	current, err := s.current(ctx, userID, refreshTokenID)
	if err != nil {
		return 0, err
	}
	if current == uuid.Nil {
		// Without a session of its own, "everywhere else" is everywhere:
		// refuse rather than guess.
		return 0, ErrSessionUnknown
	}
	var n int
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var signErr error
		n, signErr = s.store.SignOutOtherSessions(ctx, userID, current)
		return signErr
	})
	if err == nil && n > 0 {
		endStreams(ctx, s.live, userID)
	}
	return n, err
}

// SetNotifyNewSignIn turns the new-browser email on or off.
func (s *SessionListService) SetNotifyNewSignIn(ctx context.Context, userID uuid.UUID, on bool) (User, error) {
	return s.store.SetNotifyNewSignIn(ctx, userID, on)
}

// NoteSignIn records a sign-in from the browser that holds deviceToken
// (the vaultly_device cookie; empty or malformed: a browser not seen
// before) and returns the token it should hold from now on. The first
// sign-in from a browser emails the owner, unless it's the account's first
// browser or they turned the email off. Failures only log: a sign-in never
// fails over a notice.
func (s *SessionListService) NoteSignIn(ctx context.Context, user *User, deviceToken, ip, userAgent string) string {
	if !validDeviceToken(deviceToken) {
		deviceToken = newDeviceToken()
	}
	hash := deviceHash(deviceToken)
	hadOthers, err := s.store.HasOtherDevice(ctx, user.ID, hash)
	if err != nil {
		s.log.Warn("failed to check known browsers", zap.String("user_id", user.ID.String()), zap.Error(err))
		return deviceToken
	}
	first, err := s.store.TouchDevice(ctx, user.ID, hash)
	if err != nil {
		s.log.Warn("failed to record a browser", zap.String("user_id", user.ID.String()), zap.Error(err))
		return deviceToken
	}
	if first && hadOthers && user.NotifyNewSignIn {
		notice := SignInNotice{Browser: BrowserSummary(userAgent), IPAddress: ip, At: s.now()}
		if err := s.emails.NotifyNewSignIn(ctx, user, &notice); err != nil {
			s.log.Error("failed to queue new sign-in notice", zap.String("user_id", user.ID.String()), zap.Error(err))
		}
	}
	return deviceToken
}

func (s *SessionListService) current(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) (uuid.UUID, error) {
	if refreshTokenID == nil {
		return uuid.Nil, nil
	}
	family, err := s.families.SessionFamily(ctx, userID, *refreshTokenID)
	if errors.Is(err, ErrSessionUnknown) {
		return uuid.Nil, nil
	}
	return family, err
}

// deviceTokenBytes is the device cookie's randomness: 256 bits.
const deviceTokenBytes = 32

func newDeviceToken() string {
	b := make([]byte, deviceTokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return base64.RawURLEncoding.EncodeToString(b)
}

func validDeviceToken(t string) bool {
	b, err := base64.RawURLEncoding.DecodeString(t)
	return err == nil && len(b) == deviceTokenBytes
}

// deviceHash is what's stored: a high-entropy token needs no slow hash.
func deviceHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
