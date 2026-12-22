package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Device login (Slice 8.2, ADR-066): the CLI signs a person in through the
// browser, as in RFC 8628. The CLI asks for a pair of codes; the person
// opens the web app, signed in, enters the short user code and approves;
// the CLI, polling with the long device code, receives an ordinary
// session, listed and revocable like any browser's.

const (
	// DeviceLoginTTL is how long a pair of codes waits for approval.
	DeviceLoginTTL = 10 * time.Minute
	// DeviceLoginInterval is how often the CLI may poll.
	DeviceLoginInterval = 5 * time.Second
	// userCodeAlphabet has no vowels (no words) and no look-alikes.
	userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"
	userCodeLen      = 8
	deviceCodeBytes  = 32
)

// Device login states.
const (
	DeviceLoginPending  = "pending"
	DeviceLoginApproved = "approved"
	DeviceLoginDenied   = "denied"
)

// Device login errors. The polling ones carry RFC 8628's meanings.
var (
	ErrDeviceLoginNotFound = errors.New("device login not found or expired")
	ErrDeviceLoginPending  = errors.New("device login awaiting approval")
	ErrDeviceLoginSlowDown = errors.New("device login polled too often")
	ErrDeviceLoginDenied   = errors.New("device login denied")
	ErrDeviceLoginExpired  = errors.New("device login expired")
	// errNoFreeUserCode: every user code tried was taken, which is
	// vanishingly unlikely.
	errNoFreeUserCode = errors.New("device login: no free user code")
)

// DeviceLoginRequest is a pending request as the approver sees it.
type DeviceLoginRequest struct {
	UserCode  string
	IPAddress string
	UserAgent string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// DeviceLoginStart is what the CLI gets back: the device code is its
// secret; the user code is what the person types.
type DeviceLoginStart struct {
	DeviceCode string
	UserCode   string
	ExpiresAt  time.Time
	Interval   time.Duration
}

// DeviceLoginApproval is who approved a sign-in, and marks the password they
// had: a new one ends approvals not collected yet, as it ends sessions
// (ADR-082).
type DeviceLoginApproval struct {
	UserID   uuid.UUID
	Password string
}

// Still reports whether the approver's password is the one they approved with.
func (a DeviceLoginApproval) Still(u *User) bool { return a.Password == passwordMark(u.PasswordHash) }

// DeviceLoginStore keeps pending requests until they expire. Device codes
// are stored only as hashes.
type DeviceLoginStore interface {
	// Create stores a pending request under both codes; ErrDeviceLoginNotFound
	// never, but a taken user code is reported as ok=false.
	Create(ctx context.Context, deviceHash []byte, userCode string, req *DeviceLoginRequest, ttl time.Duration) (ok bool, err error)
	// Lookup returns the pending request behind a user code.
	Lookup(ctx context.Context, userCode string) (DeviceLoginRequest, error)
	// Decide moves a pending request to approved (by whom) or denied.
	Decide(ctx context.Context, userCode, state string, by DeviceLoginApproval) error
	// Poll reports a request's state for the device code, refusing polls
	// closer together than interval. An approved request is leased to the
	// poll that sees it (others see it pending) until Finish or Release,
	// so it yields one session.
	Poll(ctx context.Context, deviceHash []byte, interval time.Duration) (state string, by DeviceLoginApproval, err error)
	// Finish ends a request whose session was issued.
	Finish(ctx context.Context, deviceHash []byte) error
	// Release hands a leased approval back, for the next poll.
	Release(ctx context.Context, deviceHash []byte) error
}

// DeviceLoginService runs the flow. Issuing the session is the handler's,
// as for every sign-in.
type DeviceLoginService struct {
	store DeviceLoginStore
	now   func() time.Time
}

// NewDeviceLoginService wires the service.
func NewDeviceLoginService(store DeviceLoginStore) *DeviceLoginService {
	return &DeviceLoginService{store: store, now: time.Now}
}

// Start creates a pair of codes for a CLI at ip with userAgent.
func (s *DeviceLoginService) Start(ctx context.Context, ip, userAgent string) (DeviceLoginStart, error) {
	now := s.now()
	req := DeviceLoginRequest{IPAddress: ip, UserAgent: truncate(userAgent, 512), CreatedAt: now, ExpiresAt: now.Add(DeviceLoginTTL)}
	device := make([]byte, deviceCodeBytes)
	if _, err := rand.Read(device); err != nil {
		return DeviceLoginStart{}, err
	}
	deviceCode := base64.RawURLEncoding.EncodeToString(device)
	// A user code collides once in billions; retry a few times anyway.
	for range 5 {
		userCode, err := newUserCode()
		if err != nil {
			return DeviceLoginStart{}, err
		}
		req.UserCode = userCode
		ok, err := s.store.Create(ctx, hashDeviceCode(deviceCode), userCode, &req, DeviceLoginTTL)
		if err != nil {
			return DeviceLoginStart{}, err
		}
		if ok {
			return DeviceLoginStart{DeviceCode: deviceCode, UserCode: userCode, ExpiresAt: req.ExpiresAt, Interval: DeviceLoginInterval}, nil
		}
	}
	return DeviceLoginStart{}, errNoFreeUserCode
}

// Lookup returns the pending request behind userCode, as typed.
func (s *DeviceLoginService) Lookup(ctx context.Context, userCode string) (DeviceLoginRequest, error) {
	code, ok := NormalizeUserCode(userCode)
	if !ok {
		return DeviceLoginRequest{}, ErrDeviceLoginNotFound
	}
	return s.store.Lookup(ctx, code)
}

// Approve lets the CLI waiting on userCode sign in as user.
func (s *DeviceLoginService) Approve(ctx context.Context, userCode string, user *User) error {
	return s.decide(ctx, userCode, DeviceLoginApproved, DeviceLoginApproval{UserID: user.ID, Password: passwordMark(user.PasswordHash)})
}

// Deny turns the CLI waiting on userCode away.
func (s *DeviceLoginService) Deny(ctx context.Context, userCode string) error {
	return s.decide(ctx, userCode, DeviceLoginDenied, DeviceLoginApproval{})
}

func (s *DeviceLoginService) decide(ctx context.Context, userCode, state string, by DeviceLoginApproval) error {
	code, ok := NormalizeUserCode(userCode)
	if !ok {
		return ErrDeviceLoginNotFound
	}
	return s.store.Decide(ctx, code, state, by)
}

// Poll answers the CLI: the approval to sign in with (check it Still holds), else one of
// ErrDeviceLoginPending, ErrDeviceLoginSlowDown, ErrDeviceLoginDenied or
// ErrDeviceLoginExpired.
func (s *DeviceLoginService) Poll(ctx context.Context, deviceCode string) (DeviceLoginApproval, error) {
	if deviceCode == "" || len(deviceCode) > 128 {
		return DeviceLoginApproval{}, ErrDeviceLoginExpired
	}
	state, by, err := s.store.Poll(ctx, hashDeviceCode(deviceCode), DeviceLoginInterval)
	switch {
	case errors.Is(err, ErrDeviceLoginNotFound):
		return DeviceLoginApproval{}, ErrDeviceLoginExpired
	case err != nil:
		return DeviceLoginApproval{}, err
	}
	switch state {
	case DeviceLoginApproved:
		return by, nil
	case DeviceLoginDenied:
		return DeviceLoginApproval{}, ErrDeviceLoginDenied
	default:
		return DeviceLoginApproval{}, ErrDeviceLoginPending
	}
}

// Issued ends the sign-in behind deviceCode once its session is issued.
func (s *DeviceLoginService) Issued(ctx context.Context, deviceCode string) error {
	return s.store.Finish(ctx, hashDeviceCode(deviceCode))
}

// IssueFailed hands the approval back when issuing the session failed, so
// the CLI's next poll tries again instead of starting over.
func (s *DeviceLoginService) IssueFailed(ctx context.Context, deviceCode string) error {
	return s.store.Release(ctx, hashDeviceCode(deviceCode))
}

func hashDeviceCode(code string) []byte {
	sum := sha256.Sum256([]byte("vaultly/device-code/v1:" + code))
	return sum[:]
}

// newUserCode returns XXXX-XXXX from userCodeAlphabet, uniformly: 256 is
// not a multiple of 20, so bytes past the largest multiple are redrawn.
func newUserCode() (string, error) {
	const limit = 256 - 256%len(userCodeAlphabet)
	out := make([]byte, 0, userCodeLen+1)
	buf := make([]byte, 16)
	for len(out) < userCodeLen+1 {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= limit {
				continue
			}
			if len(out) == userCodeLen/2 {
				out = append(out, '-')
			}
			out = append(out, userCodeAlphabet[int(b)%len(userCodeAlphabet)])
			if len(out) == userCodeLen+1 {
				break
			}
		}
	}
	return string(out), nil
}

// NormalizeUserCode accepts a user code as people type it (any case, with
// or without the dash or spaces) and returns it as issued.
func NormalizeUserCode(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch {
		case r == '-' || r == ' ':
			continue
		case strings.ContainsRune(userCodeAlphabet, r):
			b.WriteRune(r)
		default:
			return "", false
		}
	}
	s := b.String()
	if len(s) != userCodeLen {
		return "", false
	}
	return s[:userCodeLen/2] + "-" + s[userCodeLen/2:], true
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
