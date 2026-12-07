package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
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
	// ErrShareLinkNeedsUnlock: a password-protected link was revealed
	// without a valid unlock token.
	ErrShareLinkNeedsUnlock = errors.New("share link must be unlocked first")
	// ErrShareLinkNotProtected: unlock on a link without a password.
	ErrShareLinkNotProtected = errors.New("share link has no password")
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
	ShareMaxViewsLimit  = 1000
	SharePasswordMinLen = 8
	SharePasswordMaxLen = 72 // bcrypt's input limit
	ShareUnlockTTL      = 5 * time.Minute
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
	CreatedAt     time.Time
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
	default:
		return ShareStateActive
	}
}

// PasswordProtected reports whether the link needs a password.
func (l *ShareLink) PasswordProtected() bool { return l.HasPassword }

// NewShareLinkRecord is a link to insert.
type NewShareLinkRecord struct {
	WorkspaceID     uuid.UUID
	SecretID        uuid.UUID
	SecretVersionID uuid.UUID
	TokenHash       string
	PasswordHash    string
	MaxViews        *int
	ExpiresAt       time.Time
	CreatedBy       uuid.UUID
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
	// ConsumeView atomically spends one view of a usable link and returns
	// the new count, or ErrShareLinkUnusable.
	ConsumeView(ctx context.Context, id uuid.UUID) (int, error)
	// List pages a workspace's links into vaults viewerID can open;
	// secretID and createdBy, when set, narrow it to one secret's or one
	// person's.
	List(ctx context.Context, workspaceID, viewerID uuid.UUID, secretID, createdBy *uuid.UUID, activeOnly bool, limit, offset int) (ShareLinkPage, error)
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
	grants     GrantHolder
	cipher     SecretCipher
	unlocks    ShareUnlockStore
	throttle   LoginThrottle
	audit      AuditRecorder
	tx         Transactor
	bcryptCost int
	now        func() time.Time
}

// ShareDeps are ShareService's collaborators.
type ShareDeps struct {
	Links    ShareLinkStore
	Secrets  SecretStore
	Vaults   VaultGate
	Grants   GrantHolder
	Cipher   SecretCipher
	Unlocks  ShareUnlockStore
	Throttle LoginThrottle
	Audit    AuditRecorder
	Tx       Transactor
	// BcryptCost for link passwords; 0 means 12 (SECURITY.md §6).
	BcryptCost int
}

// NewShareService returns a ShareService.
func NewShareService(d *ShareDeps) *ShareService {
	cost := d.BcryptCost
	if cost == 0 {
		cost = shareDefaultBcryptCost
	}
	return &ShareService{
		links: d.Links, secrets: d.Secrets, vaults: d.Vaults, grants: d.Grants, cipher: d.Cipher, unlocks: d.Unlocks,
		throttle: d.Throttle, audit: d.Audit, tx: d.Tx, bcryptCost: cost, now: time.Now,
	}
}

// ShareInput is a new link's options.
type ShareInput struct {
	TTL      string
	MaxViews *int
	Password string
}

// CreatedShareLink is a new link and its token. The token is returned once;
// only its hash is stored.
type CreatedShareLink struct {
	Link  ShareLink
	Token string
}

// Create shares a secret's current version (a snapshot: later edits don't
// change what the link shows).
func (s *ShareService) Create(ctx context.Context, ref SecretRef, userID uuid.UUID, in ShareInput) (CreatedShareLink, error) {
	a, err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermShareSecrets)
	if err != nil {
		return CreatedShareLink{}, err
	}
	secret, err := s.shareable(ctx, ref)
	if err != nil {
		return CreatedShareLink{}, err
	}
	ttl, passwordHash, err := s.prepareShare(in)
	if err != nil {
		return CreatedShareLink{}, err
	}
	version, err := s.secrets.CurrentVersion(ctx, ref)
	if err != nil {
		return CreatedShareLink{}, err
	}
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return CreatedShareLink{}, fmt.Errorf("generate share token: %w", err)
	}

	var link ShareLink
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		// A grant-holder's grant is held steady until commit, so a revoke
		// racing this either sees the new link and revokes it, or ran first
		// and this fails (ADR-044).
		if !opensEveryVault(a.Role) {
			if holdErr := s.grants.HoldLive(ctx, ref.VaultID, a.UserID); holdErr != nil {
				return holdErr
			}
		}
		var createErr error
		link, createErr = s.links.Create(ctx, &NewShareLinkRecord{
			WorkspaceID: ref.WorkspaceID, SecretID: ref.SecretID, SecretVersionID: version.ID,
			TokenHash: token.Hash, PasswordHash: passwordHash, MaxViews: in.MaxViews,
			ExpiresAt: token.ExpiresAt, CreatedBy: userID,
		})
		if createErr != nil {
			return createErr
		}
		link.SecretLabel, link.VaultID, link.VersionNumber = secret.Label, ref.VaultID, version.Number
		return s.record(ctx, &link, actor(userID), "", AuditShareLinkCreated, map[string]any{
			"ttl": in.TTL, "maxViews": in.MaxViews, "passwordProtected": passwordHash != "",
			metaVersion: version.Number, "expiresAt": link.ExpiresAt.UTC().Format(time.RFC3339),
		})
	})
	if err != nil {
		return CreatedShareLink{}, err
	}
	return CreatedShareLink{Link: link, Token: token.Plain}, nil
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

// prepareShare validates a new link's options and hashes its password.
func (s *ShareService) prepareShare(in ShareInput) (time.Duration, string, error) {
	ttl, ok := ShareTTLs[in.TTL]
	if !ok {
		return 0, "", invalidField("ttl", "must be one of: 1h, 24h, 7d")
	}
	if in.MaxViews != nil && (*in.MaxViews < 1 || *in.MaxViews > ShareMaxViewsLimit) {
		return 0, "", invalidField("maxViews", "must be between 1 and %d", ShareMaxViewsLimit)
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
	meta["vaultId"] = l.VaultID.String()
	return &AuditEvent{
		WorkspaceID: l.WorkspaceID, ActorID: actorID, ActorLabel: actorLabel, Action: action,
		ResourceType: ResourceShareLink, ResourceID: actor(l.ID), ResourceLabel: l.SecretLabel, Metadata: meta,
	}
}

// lookup resolves a token to a link, mapping every unusable state to its
// error. A malformed token is simply not found.
func (s *ShareService) lookup(ctx context.Context, token string) (ShareLink, string, error) {
	hash, err := opaquetoken.Hash(token)
	if err != nil || len(token) != 64 {
		return ShareLink{}, "", ErrShareLinkNotFound
	}
	link, err := s.links.GetByTokenHash(ctx, hash)
	if err != nil {
		return ShareLink{}, "", err
	}
	return link, hash, stateErr(link.State(s.now()))
}

func stateErr(state ShareState) error {
	switch state {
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
		if recErr := s.record(ctx, &link, nil, shareRecipient, AuditShareLinkUnlockFailed, map[string]any{"attempt": n}); recErr != nil {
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
		count, consumeErr := s.links.ConsumeView(ctx, link.ID)
		if errors.Is(consumeErr, ErrShareLinkUnusable) {
			// Lost a race with expiry, revocation or the last view.
			current, getErr := s.links.GetByTokenHash(ctx, linkHash)
			if getErr != nil {
				return getErr
			}
			if linkStateErr := stateErr(current.State(s.now())); linkStateErr != nil {
				return linkStateErr
			}
			return ErrShareLinkExpired
		}
		if consumeErr != nil {
			return consumeErr
		}
		link.ViewCount = count
		version, versionErr := s.secrets.GetVersion(ctx, link.SecretRef(), link.SecretVersionID)
		if versionErr != nil {
			return versionErr
		}
		var openErr error
		if fields, openErr = openSecretFields(s.cipher, link.SecretID, version.ID, version.FieldsEnc); openErr != nil {
			return openErr
		}
		return s.record(ctx, &link, nil, shareRecipient, AuditShareLinkViewed, map[string]any{
			metaViewCount: count, "maxViews": link.MaxViews, "passwordProtected": link.PasswordProtected(),
			metaVersion: link.VersionNumber,
		})
	})
	if err != nil {
		return ShareLink{}, nil, err
	}
	return link, fields, nil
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
func (s *ShareService) List(ctx context.Context, workspaceID uuid.UUID, secretID *uuid.UUID, activeOnly bool, limit, offset int) (ShareLinkPage, error) {
	a, err := requirePermission(ctx, workspaceID, PermShareSecrets)
	if err != nil {
		return ShareLinkPage{}, err
	}
	var createdBy *uuid.UUID
	if !a.Role.Can(PermManageShareLinks) {
		createdBy = &a.UserID
	}
	return s.links.List(ctx, workspaceID, a.UserID, secretID, createdBy, activeOnly, limit, offset)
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
