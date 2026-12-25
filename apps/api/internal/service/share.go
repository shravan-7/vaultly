package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
)

// Share link errors (Slice 1.8, ADR-036).
var (
	// ErrShareLinkNotFound: no link for this token (or a malformed token).
	ErrShareLinkNotFound = errors.New("share link not found")
	// ErrShareLinkExpired: revoked, past its expiry, or its secret is gone.
	ErrShareLinkExpired = errors.New("share link expired")
	// ErrShareLinkExhausted: every allowed view has been used.
	ErrShareLinkExhausted = errors.New("share link view limit reached")
	// ErrShareLinkWrongPassword: the unlock password didn't match.
	ErrShareLinkWrongPassword = errors.New("wrong share link password")
	// ErrShareLinkLocked: too many wrong passwords for this link.
	ErrShareLinkLocked = errors.New("share link locked after too many attempts")
	// ErrShareLinkLifetimeLocked: the link has had too many wrong passwords
	// over its life (ShareUnlockLifetimeMax) and takes no more guesses.
	ErrShareLinkLifetimeLocked = errors.New("share link locked for good after too many wrong passwords")
	// ErrShareLinkNeedsUnlock: a password-protected link was revealed
	// without a valid unlock token.
	ErrShareLinkNeedsUnlock = errors.New("share link must be unlocked first")
	// ErrShareLinkNotProtected: unlock on a link without a password.
	ErrShareLinkNotProtected = errors.New("share link has no password")
	// ErrSharingDisabled: the operator turned share links off
	// (SHARE_LINKS_ENABLED=false).
	ErrSharingDisabled = errors.New("share links are turned off on this instance")
	// ErrSecretExpired: the action is blocked because the secret expired.
	ErrSecretExpired = errors.New("secret expired")
)

// Share link audit actions and resource type.
const (
	AuditShareLinkCreated      = "share_link.created"
	AuditShareLinkViewed       = "share_link.viewed"
	AuditShareLinkRevoked      = "share_link.revoked"
	AuditShareLinkUnlocked     = "share_link.unlocked"
	AuditShareLinkUnlockFailed = "share_link.unlock_failed"
	ResourceShareLink          = "share_link"
	// shareRecipient names the anonymous viewer in the audit log.
	shareRecipient = "share link recipient"
)

// Share link policy.
const (
	ShareMaxViewsLimit = 1000
	// ShareRecipientMaxLen is in characters, as the column counts them.
	ShareRecipientMaxLen = 100
	SharePasswordMinLen  = 8
	SharePasswordMaxLen  = 72 // bcrypt's input limit
	ShareUnlockTTL       = 5 * time.Minute
	// ShareMinExpiry and ShareMaxExpiry bound a custom expiry (ADR-055).
	ShareMinExpiry = 5 * time.Minute
	ShareMaxExpiry = 30 * 24 * time.Hour
	// ShareUnlockLifetimeMax is the wrong passwords a link accepts in its
	// whole life, however many addresses they come from (ADR-055).
	ShareUnlockLifetimeMax = 700
	// ShareViewHistoryMax is how many view rows a link keeps when it has no
	// view limit (a limited link keeps at most ShareMaxViewsLimit anyway).
	ShareViewHistoryMax = 1000
	// ShareViewsPageSize is the views the detail returns; older ones come
	// by cursor.
	ShareViewsPageSize = 50
	// shareViewUserAgentMax bounds a stored browser string.
	shareViewUserAgentMax = 512
	// Wrong passwords are counted per visitor (link + client address, IPv6
	// grouped by /64), so one visitor guessing can't lock the real recipient
	// out. Per-link caps (15 minutes and a day) bound a guess spread across
	// many addresses: a 7-day link allows at most ~700 guesses in all
	// (ADR-036 §2, revised).
	shareUnlockMaxAttempts     = 10
	shareUnlockLinkMaxAttempts = 30
	shareUnlockLinkDailyMax    = 100
	shareUnlockLockout         = 15 * time.Minute
	shareUnlockLinkDailyWindow = 24 * time.Hour
	shareDefaultBcryptCost     = 12
	shareUnlockThrottlePrefix  = "share:"
)

// ShareTTLs are the lifetimes a link can be created with.
var ShareTTLs = map[string]time.Duration{
	"1h":  time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
}

// ShareLink is a link's stored state. PasswordHash never leaves the service.
type ShareLink struct {
	ID              uuid.UUID
	WorkspaceID     uuid.UUID
	VaultID         uuid.UUID
	SecretID        uuid.UUID
	SecretVersionID uuid.UUID
	// HasPassword reports a password is set. PasswordHash is only loaded
	// where it's needed (the public lookup), never in listings.
	HasPassword   bool
	SecretLabel   string
	SecretType    SecretType
	VersionNumber int
	PasswordHash  string
	MaxViews      *int
	ViewCount     int
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	CreatedBy     uuid.UUID
	// CreatorName and CreatorEmail are loaded by the listing only.
	CreatorName  string
	CreatorEmail string
	CreatedAt    time.Time
	// FailedUnlocks is the wrong passwords the link has had, for ever.
	FailedUnlocks int
	// WorkspaceName and SharerName say who shared it, for the recipient.
	// Loaded by the public lookup only; the sharer is named by display name,
	// never by email.
	WorkspaceName string
	SharerName    string
	// LastViewedAt is when the link was last opened; nil if never.
	LastViewedAt *time.Time
	// NotifyOnView: the creator is emailed when the link is opened.
	NotifyOnView bool
	// Recipient is who the link was made for, in its maker's words; may be
	// empty. For the workspace only: whoever opens the link never sees it.
	Recipient string
	// SecretLive is false once the secret is trashed or its vault or
	// workspace deleted: the link then no longer works.
	SecretLive bool
}

// ShareState is a link's state at a moment: whether it still opens, and if
// not, why.
type ShareState string

// Share link states.
const (
	ShareStateActive    ShareState = "active"
	ShareStateExpired   ShareState = "expired"
	ShareStateExhausted ShareState = "exhausted"
	ShareStateRevoked   ShareState = "revoked"
	ShareStateLocked    ShareState = "locked"
)

// State is the link's state at now.
func (l *ShareLink) State(now time.Time) ShareState {
	switch {
	case l.RevokedAt != nil:
		return ShareStateRevoked
	case !l.ExpiresAt.After(now) || !l.SecretLive:
		return ShareStateExpired
	case l.MaxViews != nil && l.ViewCount >= *l.MaxViews:
		return ShareStateExhausted
	case l.FailedUnlocks >= ShareUnlockLifetimeMax:
		return ShareStateLocked
	default:
		return ShareStateActive
	}
}

// ShareStatusFilter narrows a listing to links in one state. Empty means
// ShareStatusActive.
type ShareStatusFilter string

// Share status filters: the link states, or all of them.
const (
	ShareStatusActive    ShareStatusFilter = "active"
	ShareStatusExpired   ShareStatusFilter = "expired"
	ShareStatusRevoked   ShareStatusFilter = "revoked"
	ShareStatusExhausted ShareStatusFilter = "exhausted"
	ShareStatusLocked    ShareStatusFilter = "locked"
	ShareStatusAll       ShareStatusFilter = "all"
)

// ParseShareStatus validates a ?status= value; empty means active.
func ParseShareStatus(raw string) (ShareStatusFilter, error) {
	switch f := ShareStatusFilter(raw); f {
	case "":
		return ShareStatusActive, nil
	case ShareStatusActive, ShareStatusExpired, ShareStatusRevoked, ShareStatusExhausted, ShareStatusLocked, ShareStatusAll:
		return f, nil
	default:
		return "", invalidField("status", "must be one of: active, expired, revoked, exhausted, locked, all")
	}
}

// PasswordProtected reports whether the link needs a password.
func (l *ShareLink) PasswordProtected() bool { return l.HasPassword }

// NewShareLinkRecord is a link to insert.
type NewShareLinkRecord struct {
	WorkspaceID     uuid.UUID
	VaultID         uuid.UUID
	SecretID        uuid.UUID
	SecretVersionID uuid.UUID
	TokenHash       string
	PasswordHash    string
	MaxViews        *int
	ExpiresAt       time.Time
	CreatedBy       uuid.UUID
	NotifyOnView    bool
	Recipient       string
}

// ShareView is one time a link was opened, as its creator sees it. The
// address and browser are kept for the creator only; the public page never
// shows anything about viewers.
type ShareView struct {
	ID        uuid.UUID
	ViewedAt  time.Time
	IP        string
	UserAgent string
}

// Browser is a short description of the viewer's browser.
func (v *ShareView) Browser() string { return BrowserSummary(v.UserAgent) }

// ShareViewPage is a page of views, newest first. NextCursor is empty on
// the last page.
type ShareViewPage struct {
	Views      []ShareView
	NextCursor string
}

// ShareLinkDetail is a link with its newest views.
type ShareLinkDetail struct {
	Link  ShareLink
	Views ShareViewPage
}

// ShareOpenedNotice is who to email that their link was opened.
type ShareOpenedNotice struct {
	CreatorEmail string
	SecretLabel  string
}

// ShareOpenedEmail is the "your link was opened" email. It never carries
// the secret, the link's URL or its token.
type ShareOpenedEmail struct {
	To          string
	SecretLabel string
	OpenedAt    time.Time
	Browser     string
}

// ShareOpenedMailer queues the email (the sealing outbox, ADR-040).
type ShareOpenedMailer interface {
	SendShareOpenedEmail(ctx context.Context, e *ShareOpenedEmail) error
}

// ShareLinkPage is one page of a listing.
type ShareLinkPage struct {
	Links []ShareLink
	Total int
}

// ErrShareLinkUnusable is returned by ConsumeView when the link can't be
// viewed any more (revoked, expired or exhausted).
var ErrShareLinkUnusable = errors.New("share link unusable")

// ShareLinkStore is the persistence port for share links.
type ShareLinkStore interface {
	Create(ctx context.Context, rec *NewShareLinkRecord) (ShareLink, error)
	// GetByTokenHash returns the link for a token hash, or ErrShareLinkNotFound.
	GetByTokenHash(ctx context.Context, tokenHash string) (ShareLink, error)
	// RecordFailedUnlock counts a wrong password against the link's lifetime
	// cap and returns the new total, or ErrShareLinkLifetimeLocked if the cap
	// was already reached.
	RecordFailedUnlock(ctx context.Context, id uuid.UUID) (int, error)
	// ConsumeView atomically spends one view of a usable link and returns
	// the new count and the view's time, or ErrShareLinkUnusable.
	ConsumeView(ctx context.Context, id uuid.UUID) (count int, viewedAt time.Time, err error)
	// RecordView adds the view to the link's history, in the transaction
	// that spent it. With keepNewest > 0, older rows beyond that many are
	// pruned.
	RecordView(ctx context.Context, linkID uuid.UUID, v *ShareView, keepNewest int) error
	// ListViews returns up to limit views, newest first, after the cursor
	// (nil for the first page).
	ListViews(ctx context.Context, linkID uuid.UUID, after *AuditCursor, limit int) ([]ShareView, error)
	// ClaimOpenedNotice claims the right to email the creator about a view
	// (at most one per link every 5 minutes). Nil: nothing to send.
	ClaimOpenedNotice(ctx context.Context, linkID uuid.UUID) (*ShareOpenedNotice, error)
	// List pages a workspace's links into vaults viewerID can open;
	// secretID and createdBy, when set, narrow it to one secret's or one
	// person's.
	List(ctx context.Context, workspaceID, viewerID uuid.UUID, secretID, createdBy *uuid.UUID, status ShareStatusFilter, search string, limit, offset int) (ShareLinkPage, error)
	// GetVisible returns a link under the listing's visibility rule (in a
	// vault viewerID can open), or ErrShareLinkNotFound.
	GetVisible(ctx context.Context, workspaceID, viewerID, id uuid.UUID) (ShareLink, error)
	// Get returns a workspace's link, or ErrShareLinkNotFound.
	Get(ctx context.Context, workspaceID, id uuid.UUID) (ShareLink, error)
	// Revoke marks an unrevoked link revoked, or ErrShareLinkNotFound.
	Revoke(ctx context.Context, workspaceID, id uuid.UUID) error
	// RevokeAllBy revokes the still-usable links createdBy made in the
	// workspace that f selects, and returns them (Slices 2.6, 3.1).
	RevokeAllBy(ctx context.Context, workspaceID, createdBy uuid.UUID, f ShareRevokeFilter) ([]ShareLink, error)
}

// ShareUnlockStore remembers who unlocked which link, briefly. Grants are
// bound to an unlock token handed to the unlocker, not to the link alone.
type ShareUnlockStore interface {
	Grant(ctx context.Context, linkTokenHash, unlockTokenHash string, ttl time.Duration) error
	Check(ctx context.Context, linkTokenHash, unlockTokenHash string) (bool, error)
}

// ShareService creates and serves share links (ADR-006, ADR-036).
type ShareService struct {
	links      ShareLinkStore
	secrets    SecretStore
	vaults     VaultGate
	cipher     SecretCipher
	unlocks    ShareUnlockStore
	throttle   LoginThrottle
	audit      AuditRecorder
	tx         Transactor
	mailer     ShareOpenedMailer
	log        *zap.Logger
	bcryptCost int
	disabled   bool
	now        func() time.Time
}

// ShareDeps are ShareService's collaborators.
type ShareDeps struct {
	Links    ShareLinkStore
	Secrets  SecretStore
	Vaults   VaultGate
	Cipher   SecretCipher
	Unlocks  ShareUnlockStore
	Throttle LoginThrottle
	Audit    AuditRecorder
	Tx       Transactor
	// Mailer sends the "opened" emails; nil sends none.
	Mailer ShareOpenedMailer
	// Log reports emails that couldn't be queued; nil is silent.
	Log *zap.Logger
	// BcryptCost for link passwords; 0 means 12 (SECURITY.md §6).
	BcryptCost int
	// Disabled turns share links off for the instance: none can be created,
	// and existing ones don't open. They can still be listed and revoked.
	Disabled bool
}

// NewShareService returns a ShareService.
func NewShareService(d *ShareDeps) *ShareService {
	cost := d.BcryptCost
	if cost == 0 {
		cost = shareDefaultBcryptCost
	}
	log := d.Log
	if log == nil {
		log = zap.NewNop()
	}
	return &ShareService{
		links: d.Links, secrets: d.Secrets, vaults: d.Vaults, cipher: d.Cipher, unlocks: d.Unlocks,
		throttle: d.Throttle, audit: d.Audit, tx: d.Tx, mailer: d.Mailer, log: log, bcryptCost: cost, disabled: d.Disabled, now: time.Now,
	}
}

// ShareInput is a new link's options.
type ShareInput struct {
	// TTL is a preset ("1h", "24h", "7d"); ExpiresAt a custom expiry between
	// ShareMinExpiry and ShareMaxExpiry ahead. Exactly one is given.
	TTL       string
	ExpiresAt *time.Time
	// VersionID shares an older version of the secret; nil shares the
	// current one.
	VersionID *uuid.UUID
	MaxViews  *int
	Password  string
	// NotifyOnView emails the creator when the link is opened.
	NotifyOnView bool
	// Recipient is who the link is for, one line, up to ShareRecipientMaxLen
	// characters. Optional.
	Recipient string
}

// CreatedShareLink is a new link and its token. The token is returned once;
// only its hash is stored.
type CreatedShareLink struct {
	Link  ShareLink
	Token string
}

// Create shares a secret's current version (a snapshot: later edits don't
// change what the link shows).
func (s *ShareService) Create(ctx context.Context, ref SecretRef, userID uuid.UUID, options *ShareInput) (CreatedShareLink, error) {
	if s.disabled {
		return CreatedShareLink{}, ErrSharingDisabled
	}
	// The store re-checks access under row locks when it inserts.
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermShareSecrets); err != nil {
		return CreatedShareLink{}, err
	}
	secret, err := s.shareable(ctx, ref)
	if err != nil {
		return CreatedShareLink{}, err
	}
	in := *options
	in.Recipient = strings.TrimSpace(in.Recipient)
	ttl, passwordHash, err := s.prepareShare(&in)
	if err != nil {
		return CreatedShareLink{}, err
	}
	version, err := s.versionToShare(ctx, ref, in.VersionID)
	if err != nil {
		return CreatedShareLink{}, err
	}
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return CreatedShareLink{}, fmt.Errorf("generate share token: %w", err)
	}
	if in.ExpiresAt != nil {
		token.ExpiresAt = in.ExpiresAt.UTC() // exactly what was asked for
	}

	var link ShareLink
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		// Moving or trashing the secret ends its links: neither can happen
		// between here and this one being there to end.
		if _, lockErr := s.secrets.LockForUpdate(ctx, ref); lockErr != nil {
			return lockErr
		}
		var createErr error
		link, createErr = s.links.Create(ctx, &NewShareLinkRecord{
			WorkspaceID: ref.WorkspaceID, VaultID: ref.VaultID, SecretID: ref.SecretID, SecretVersionID: version.ID,
			TokenHash: token.Hash, PasswordHash: passwordHash, MaxViews: in.MaxViews,
			ExpiresAt: token.ExpiresAt, CreatedBy: userID, NotifyOnView: in.NotifyOnView, Recipient: in.Recipient,
		})
		if createErr != nil {
			return createErr
		}
		link.SecretLabel, link.VaultID, link.VersionNumber = secret.Label, ref.VaultID, version.Number
		meta := map[string]any{
			"ttl": ttlLabel(&in), "maxViews": in.MaxViews, "passwordProtected": passwordHash != "",
			"notifyOnView": in.NotifyOnView, metaVersion: version.Number, metaExpiresAt: link.ExpiresAt.UTC().Format(time.RFC3339),
		}
		if in.Recipient != "" {
			meta["recipient"] = in.Recipient
		}
		return s.record(ctx, &link, actor(userID), "", AuditShareLinkCreated, meta)
	})
	if err != nil {
		return CreatedShareLink{}, err
	}
	return CreatedShareLink{Link: link, Token: token.Plain}, nil
}

// versionToShare is the version asked for, which must be this very secret's
// (ErrSecretVersionNotFound), or its current one.
func (s *ShareService) versionToShare(ctx context.Context, ref SecretRef, id *uuid.UUID) (SecretVersion, error) {
	if id != nil {
		return s.secrets.GetVersion(ctx, ref, *id)
	}
	return s.secrets.CurrentVersion(ctx, ref)
}

// shareable returns the secret if it can be shared: not trashed (as if it
// didn't exist) and not expired.
func (s *ShareService) shareable(ctx context.Context, ref SecretRef) (Secret, error) {
	secret, err := s.secrets.Get(ctx, ref)
	if err != nil {
		return Secret{}, err
	}
	switch secret.Status {
	case SecretStatusTrashed:
		return Secret{}, ErrSecretNotFound
	case SecretStatusExpired:
		return Secret{}, ErrSecretExpired
	case SecretStatusActive:
		// shareable
	}
	return secret, nil
}

// ttlLabel is how the audit log names a link's lifetime: the preset, or
// "custom".
func ttlLabel(in *ShareInput) string {
	if in.ExpiresAt != nil {
		return "custom"
	}
	return in.TTL
}

// shareLifetime is how long the new link lasts: a preset, or the time until
// a custom expiry, which must be 5 minutes to 30 days ahead (ADR-055).
func (s *ShareService) shareLifetime(in *ShareInput) (time.Duration, error) {
	switch {
	case in.ExpiresAt != nil && in.TTL != "":
		return 0, invalidField("expiresAt", "give a ttl or an expiresAt, not both")
	case in.ExpiresAt != nil:
		ttl := in.ExpiresAt.Sub(s.now())
		if ttl < ShareMinExpiry || ttl > ShareMaxExpiry {
			return 0, invalidField("expiresAt", "must be between 5 minutes and 30 days from now")
		}
		return ttl, nil
	default:
		ttl, ok := ShareTTLs[in.TTL]
		if !ok {
			return 0, invalidField("ttl", "must be one of: 1h, 24h, 7d, or give an expiresAt")
		}
		return ttl, nil
	}
}

// prepareShare validates a new link's options and hashes its password.
func (s *ShareService) prepareShare(in *ShareInput) (time.Duration, string, error) {
	ttl, err := s.shareLifetime(in)
	if err != nil {
		return 0, "", err
	}
	if in.MaxViews != nil && (*in.MaxViews < 1 || *in.MaxViews > ShareMaxViewsLimit) {
		return 0, "", invalidField("maxViews", "must be between 1 and %d", ShareMaxViewsLimit)
	}
	if utf8.RuneCountInString(in.Recipient) > ShareRecipientMaxLen || strings.ContainsFunc(in.Recipient, unicode.IsControl) {
		return 0, "", invalidField("recipient", "must be one line of at most %d characters", ShareRecipientMaxLen)
	}
	if in.Password == "" {
		return ttl, "", nil
	}
	if len(in.Password) < SharePasswordMinLen || len(in.Password) > SharePasswordMaxLen {
		return 0, "", invalidField("password", "must be %d to %d bytes", SharePasswordMinLen, SharePasswordMaxLen)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.bcryptCost)
	if err != nil {
		return 0, "", fmt.Errorf("hash share password: %w", err)
	}
	return ttl, string(hash), nil
}

func (s *ShareService) record(ctx context.Context, l *ShareLink, actorID *uuid.UUID, actorLabel, action string, meta map[string]any) error {
	return s.audit.Record(ctx, shareLinkEvent(l, actorID, actorLabel, action, meta))
}

// metaViewCount is the audit metadata key for a link's view count.
const metaViewCount = "viewCount"

// shareLinkEvent is the audit event for something that happened to a link.
func shareLinkEvent(l *ShareLink, actorID *uuid.UUID, actorLabel, action string, meta map[string]any) *AuditEvent {
	meta["secretId"] = l.SecretID.String()
	meta[metaVaultID] = l.VaultID.String()
	return &AuditEvent{
		WorkspaceID: l.WorkspaceID, ActorID: actorID, ActorLabel: actorLabel, Action: action,
		ResourceType: ResourceShareLink, ResourceID: actor(l.ID), ResourceLabel: l.SecretLabel, Metadata: meta,
	}
}

// lookup resolves a token to a link, mapping every unusable state to its
// error. A malformed token is simply not found. With sharing off, every link
// answers as expired: the recipient learns nothing about the setting.
func (s *ShareService) lookup(ctx context.Context, token string) (ShareLink, string, error) {
	hash, err := opaquetoken.Hash(token)
	if err != nil || len(token) != 64 {
		return ShareLink{}, "", ErrShareLinkNotFound
	}
	link, err := s.links.GetByTokenHash(ctx, hash)
	if err != nil {
		return ShareLink{}, "", err
	}
	if s.disabled {
		return ShareLink{}, "", ErrShareLinkExpired
	}
	return link, hash, stateErr(link.State(s.now()))
}

func stateErr(state ShareState) error {
	switch state {
	case ShareStateLocked:
		return ErrShareLinkLifetimeLocked
	case ShareStateRevoked, ShareStateExpired:
		return ErrShareLinkExpired
	case ShareStateExhausted:
		return ErrShareLinkExhausted
	default:
		return nil
	}
}

// Inspect returns what a recipient may know before revealing: whether a
// password is needed, expiry, views left, and, for a link without a
// password, the secret's label and type. A password-protected link keeps
// even its label and type to itself until it's unlocked: they can say a lot
// ("Prod root DB password"). It never spends a view and never decrypts.
func (s *ShareService) Inspect(ctx context.Context, token string) (ShareLink, error) {
	link, _, err := s.lookup(ctx, token)
	if err != nil {
		return ShareLink{}, err
	}
	if link.PasswordProtected() {
		link.SecretLabel, link.SecretType = "", ""
		link.SharerName, link.WorkspaceName = "", ""
	}
	return link, nil
}

// Unlock checks a link's password and returns a short-lived unlock token
// (ShareUnlockTTL) that the recipient presents to Reveal. Wrong passwords
// are recorded and throttled per visitor and, at a higher cap, per link.
func (s *ShareService) Unlock(ctx context.Context, token, password string) (string, error) {
	link, linkHash, err := s.lookup(ctx, token)
	if err != nil {
		return "", err
	}
	if !link.PasswordProtected() {
		return "", ErrShareLinkNotProtected
	}
	visitorKey, n, err := s.countUnlockAttempt(ctx, link.ID)
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(link.PasswordHash), []byte(password)) != nil {
		failures, countErr := s.links.RecordFailedUnlock(ctx, link.ID)
		if countErr != nil {
			return "", countErr
		}
		if recErr := s.record(ctx, &link, nil, shareRecipient, AuditShareLinkUnlockFailed, map[string]any{"attempt": n, "linkFailures": failures}); recErr != nil {
			return "", recErr
		}
		return "", ErrShareLinkWrongPassword
	}
	// Only this visitor's count resets: the link's count is evidence of
	// guessing from elsewhere and runs out on its own.
	if resetErr := s.throttle.Reset(ctx, visitorKey); resetErr != nil {
		return "", resetErr
	}
	// No unlock without its record, as for failures.
	if recErr := s.record(ctx, &link, nil, shareRecipient, AuditShareLinkUnlocked, map[string]any{}); recErr != nil {
		return "", recErr
	}
	unlock, err := opaquetoken.Generate(ShareUnlockTTL)
	if err != nil {
		return "", err
	}
	if err := s.unlocks.Grant(ctx, linkHash, unlock.Hash, ShareUnlockTTL); err != nil {
		return "", err
	}
	return unlock.Plain, nil
}

// Reveal spends one view and returns the shared version's values. A
// password-protected link needs the unlock token from Unlock. Spending the
// view, decrypting and recording happen in one transaction: no view is spent
// without the values, and no values leave without the record.
func (s *ShareService) Reveal(ctx context.Context, token, unlockToken string) (ShareLink, SecretFields, error) {
	link, linkHash, err := s.lookup(ctx, token)
	if err != nil {
		return ShareLink{}, nil, err
	}
	if link.PasswordProtected() {
		ok, checkErr := s.checkUnlock(ctx, linkHash, unlockToken)
		if checkErr != nil {
			return ShareLink{}, nil, checkErr
		}
		if !ok {
			return ShareLink{}, nil, ErrShareLinkNeedsUnlock
		}
	}
	var fields SecretFields
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var spendErr error
		fields, spendErr = s.spendView(ctx, &link, linkHash)
		return spendErr
	})
	if err != nil {
		return ShareLink{}, nil, err
	}
	// After the commit: an email never goes out for a view that rolled
	// back, and a slow queue never holds the view's locks.
	s.notifyOpened(ctx, link.ID)
	return link, fields, nil
}

// notifyOpened emails the creator that their link was opened, if they asked
// to be told and haven't been in the last 5 minutes. The claim is committed
// before the email is queued, so concurrent views send one; an email that
// fails to queue is logged and not retried (the view itself succeeded).
func (s *ShareService) notifyOpened(ctx context.Context, linkID uuid.UUID) {
	if s.mailer == nil {
		return
	}
	notice, err := s.links.ClaimOpenedNotice(ctx, linkID)
	if err != nil {
		s.log.Warn("share link: claim opened notice", zap.Error(err))
		return
	}
	if notice == nil {
		return
	}
	if err := s.mailer.SendShareOpenedEmail(ctx, &ShareOpenedEmail{
		To: notice.CreatorEmail, SecretLabel: notice.SecretLabel, OpenedAt: s.now(),
		Browser: BrowserSummary(RequestInfoFrom(ctx).UserAgent),
	}); err != nil {
		s.log.Warn("share link: queue opened email", zap.Error(err))
	}
}

// spendView spends one view of the link and returns the shared values.
// Run it in a transaction: the count, the history row, the decryption and
// the audit record succeed or fail together, so no view is spent without
// the values and no values leave without the record.
func (s *ShareService) spendView(ctx context.Context, link *ShareLink, linkHash string) (SecretFields, error) {
	count, viewedAt, consumeErr := s.links.ConsumeView(ctx, link.ID)
	if errors.Is(consumeErr, ErrShareLinkUnusable) {
		// Lost a race with expiry, revocation or the last view.
		current, getErr := s.links.GetByTokenHash(ctx, linkHash)
		if getErr != nil {
			return nil, getErr
		}
		if linkStateErr := stateErr(current.State(s.now())); linkStateErr != nil {
			return nil, linkStateErr
		}
		return nil, ErrShareLinkExpired
	}
	if consumeErr != nil {
		return nil, consumeErr
	}
	link.ViewCount = count
	// The history row is written with the count, in this transaction,
	// so the two always agree. A link with no view limit keeps only
	// its newest rows.
	keep := 0
	if link.MaxViews == nil {
		keep = ShareViewHistoryMax
	}
	origin := RequestInfoFrom(ctx)
	if recErr := s.links.RecordView(ctx, link.ID, &ShareView{
		ViewedAt: viewedAt, IP: origin.IP, UserAgent: clipRunes(origin.UserAgent, shareViewUserAgentMax),
	}, keep); recErr != nil {
		return nil, recErr
	}
	version, versionErr := s.secrets.GetVersion(ctx, link.SecretRef(), link.SecretVersionID)
	if versionErr != nil {
		return nil, versionErr
	}
	fields, openErr := openSecretFields(s.cipher, link.SecretID, version.ID, version.FieldsEnc)
	if openErr != nil {
		return nil, openErr
	}
	if recErr := s.record(ctx, link, nil, shareRecipient, AuditShareLinkViewed, map[string]any{
		metaViewCount: count, "maxViews": link.MaxViews, "passwordProtected": link.PasswordProtected(),
		metaVersion: link.VersionNumber,
	}); recErr != nil {
		return nil, recErr
	}
	return fields, nil
}

func (s *ShareService) checkUnlock(ctx context.Context, linkHash, unlockToken string) (bool, error) {
	if unlockToken == "" {
		return false, nil
	}
	unlockHash, err := opaquetoken.Hash(unlockToken)
	if err != nil {
		return false, nil //nolint:nilerr // a malformed unlock token is simply not unlocked
	}
	return s.unlocks.Check(ctx, linkHash, unlockHash)
}

// List returns a workspace's links (or one secret's), newest first. Admins
// and the owner see everyone's; a member sees only the links they created
// (ADR-042).
func (s *ShareService) List(ctx context.Context, workspaceID uuid.UUID, secretID *uuid.UUID, status ShareStatusFilter, search string, limit, offset int) (ShareLinkPage, error) {
	a, err := requirePermission(ctx, workspaceID, PermShareSecrets)
	if err != nil {
		return ShareLinkPage{}, err
	}
	var createdBy *uuid.UUID
	if !a.Role.Can(PermManageShareLinks) {
		createdBy = &a.UserID
	}
	return s.links.List(ctx, workspaceID, a.UserID, secretID, createdBy, status, strings.TrimSpace(search), limit, offset)
}

// visible returns a link the caller may see: under the listing's rule, a
// member only their own. Anything else is not found, so a 404 doesn't
// confirm another member's link id (ADR-042, ADR-044).
func (s *ShareService) visible(ctx context.Context, workspaceID, id uuid.UUID) (ShareLink, error) {
	a, err := requirePermission(ctx, workspaceID, PermShareSecrets)
	if err != nil {
		return ShareLink{}, err
	}
	link, err := s.links.GetVisible(ctx, workspaceID, a.UserID, id)
	if err != nil {
		return ShareLink{}, err
	}
	if link.CreatedBy != a.UserID && !a.Role.Can(PermManageShareLinks) {
		return ShareLink{}, ErrShareLinkNotFound
	}
	return link, nil
}

// Detail returns a link with its newest views.
func (s *ShareService) Detail(ctx context.Context, workspaceID, id uuid.UUID) (ShareLinkDetail, error) {
	link, err := s.visible(ctx, workspaceID, id)
	if err != nil {
		return ShareLinkDetail{}, err
	}
	views, err := s.viewsPage(ctx, link.ID, nil, ShareViewsPageSize)
	if err != nil {
		return ShareLinkDetail{}, err
	}
	return ShareLinkDetail{Link: link, Views: views}, nil
}

// Views returns older views of a link, after the cursor a previous page
// gave.
func (s *ShareService) Views(ctx context.Context, workspaceID, id uuid.UUID, cursor string, limit int) (ShareViewPage, error) {
	link, err := s.visible(ctx, workspaceID, id)
	if err != nil {
		return ShareViewPage{}, err
	}
	var after *AuditCursor
	if cursor != "" {
		c, decodeErr := DecodeAuditCursor(cursor)
		if decodeErr != nil {
			return ShareViewPage{}, decodeErr
		}
		after = &c
	}
	return s.viewsPage(ctx, link.ID, after, min(max(limit, 1), ShareViewsPageSize))
}

func (s *ShareService) viewsPage(ctx context.Context, linkID uuid.UUID, after *AuditCursor, limit int) (ShareViewPage, error) {
	rows, err := s.links.ListViews(ctx, linkID, after, limit+1)
	if err != nil {
		return ShareViewPage{}, err
	}
	page := ShareViewPage{Views: rows}
	if len(rows) > limit {
		page.Views = rows[:limit]
		last := page.Views[limit-1]
		page.NextCursor = EncodeAuditCursor(AuditCursor{CreatedAt: last.ViewedAt, ID: last.ID})
	}
	return page, nil
}

// clipRunes shortens s to at most n runes.
func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Revoke ends a link immediately. A member may revoke only links they
// created; someone else's answers as not found (ADR-042). Who revokes is the
// actor on the context.
func (s *ShareService) Revoke(ctx context.Context, workspaceID, id uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermShareSecrets)
	if err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		link, err := s.links.Get(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		if link.CreatedBy != a.UserID && !a.Role.Can(PermManageShareLinks) {
			// As if it didn't exist: a member's view of links is their own,
			// and a 403 would confirm another member's link id.
			return ErrShareLinkNotFound
		}
		if err := s.links.Revoke(ctx, workspaceID, id); err != nil {
			return err
		}
		return s.record(ctx, &link, actor(a.UserID), "", AuditShareLinkRevoked, map[string]any{metaViewCount: link.ViewCount})
	})
}

// visitorAddress is who a visitor's unlock attempts are counted under: the
// client IP the HTTP layer resolved (the trusted RealIP). An IPv6 address is
// reduced to its /64, the block one subscriber typically controls, so
// rotating through it doesn't reset the count.
func visitorAddress(ctx context.Context) string {
	raw := RequestInfoFrom(ctx).IP
	addr, err := netip.ParseAddr(raw)
	switch {
	case err != nil:
		if raw == "" {
			return "unknown"
		}
		return raw
	case addr.Is4() || addr.Is4In6():
		return addr.Unmap().String()
	default:
		prefix, prefixErr := addr.Prefix(64)
		if prefixErr != nil {
			return addr.String()
		}
		return prefix.String()
	}
}

// countUnlockAttempt counts one unlock attempt against the visitor (link +
// client address) and, at higher caps, the link over 15 minutes and over a
// day. It returns the visitor's key and attempt number, or
// ErrShareLinkLocked past any limit. A visitor already locked out adds
// nothing to the link's counts.
func (s *ShareService) countUnlockAttempt(ctx context.Context, linkID uuid.UUID) (visitorKey string, attempt int64, err error) {
	linkKey := shareUnlockThrottlePrefix + linkID.String()
	visitorKey = linkKey + ":ip:" + visitorAddress(ctx)
	attempt, err = s.throttle.Attempt(ctx, visitorKey, shareUnlockMaxAttempts, shareUnlockLockout)
	if err != nil {
		return "", 0, err
	}
	if attempt > shareUnlockMaxAttempts {
		return "", 0, ErrShareLinkLocked
	}
	limits := []struct {
		key    string
		max    int64
		window time.Duration
	}{
		{linkKey, shareUnlockLinkMaxAttempts, shareUnlockLockout},
		{linkKey + ":day", shareUnlockLinkDailyMax, shareUnlockLinkDailyWindow},
	}
	for i := range limits {
		limit := &limits[i]
		total, err := s.throttle.Attempt(ctx, limit.key, limit.max, limit.window)
		if err != nil {
			return "", 0, err
		}
		if total > limit.max {
			return "", 0, ErrShareLinkLocked
		}
	}
	return visitorKey, attempt, nil
}

// SecretRef locates the secret the link shares.
func (l *ShareLink) SecretRef() SecretRef {
	return SecretRef{WorkspaceID: l.WorkspaceID, VaultID: l.VaultID, SecretID: l.SecretID}
}
