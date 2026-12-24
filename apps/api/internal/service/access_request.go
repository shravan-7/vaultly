package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Access requests (Slice 3.2, ADR-045): a member or viewer asks for a vault
// they can't open, and an owner or admin approves (creating the grant,
// ADR-044) or rejects. The request records who asked and who decided; the
// grant is what decides access.

// Access request audit actions and resource type.
const (
	AuditAccessRequested  = "access.requested"
	AuditAccessApproved   = "access.approved"
	AuditAccessRejected   = "access.rejected"
	AuditAccessWithdrawn  = "access.withdrawn"
	ResourceAccessRequest = "access_request"
)

// AccessRequestStatus is where a request stands.
type AccessRequestStatus string

// Request statuses. pending → approved | rejected | withdrawn; approved →
// expired when its grant runs out (Slice 3.3).
const (
	AccessRequestPending   AccessRequestStatus = "pending"
	AccessRequestApproved  AccessRequestStatus = "approved"
	AccessRequestRejected  AccessRequestStatus = "rejected"
	AccessRequestWithdrawn AccessRequestStatus = "withdrawn"
	AccessRequestExpired   AccessRequestStatus = "expired"
)

// Valid reports whether st is a known status.
func (st AccessRequestStatus) Valid() bool {
	switch st {
	case AccessRequestPending, AccessRequestApproved, AccessRequestRejected, AccessRequestWithdrawn, AccessRequestExpired:
		return true
	}
	return false
}

// Access request limits.
const (
	AccessRequestTextMaxLen = 500
	// AccessRequestHourlyBudget caps new requests per person per hour, so
	// requests can't be used to flood admins' inboxes.
	AccessRequestHourlyBudget = 20
)

var (
	// ErrAccessRequestNotFound: no such request in the workspace (or, for
	// withdrawing, not the caller's).
	ErrAccessRequestNotFound = errors.New("access request not found")
	// ErrAccessRequestNotPending: it was already decided or withdrawn; a
	// second reviewer acting at once lands here (409).
	ErrAccessRequestNotPending = errors.New("access request is no longer pending")
	// ErrAccessRequestDuplicate: a request for this vault is already pending.
	ErrAccessRequestDuplicate = errors.New("an access request for this vault is already pending")
	// ErrAccessRequestHasAccess: the caller can already open the vault.
	ErrAccessRequestHasAccess = errors.New("you can already open this vault")
	// ErrAccessRequestRequesterGone: the requester is no longer a member.
	ErrAccessRequestRequesterGone = errors.New("the requester is no longer a member")
	// ErrAccessRequestRateLimited: over the per-person hourly budget.
	ErrAccessRequestRateLimited = errors.New("too many access requests")
	// ErrInvalidAccessRequestText: a message or reason over the limit.
	ErrInvalidAccessRequestText = errors.New("access request text too long")
	// ErrInvalidAccessRequestStatus: an unknown status filter.
	ErrInvalidAccessRequestStatus = errors.New("invalid access request status")
)

// AccessRequest is a request as lists and emails show it.
type AccessRequest struct {
	ID              uuid.UUID
	WorkspaceID     uuid.UUID
	VaultID         uuid.UUID
	VaultName       string
	RequesterID     uuid.UUID
	RequesterEmail  string
	RequesterName   string
	Message         string
	Status          AccessRequestStatus
	ReviewedBy      *uuid.UUID
	ReviewerEmail   string
	ReviewedAt      *time.Time
	GrantExpiresAt  *time.Time
	RejectionReason string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// AccessRequestPage is one page of requests and the filtered total.
type AccessRequestPage struct {
	Requests []AccessRequest
	Total    int
}

// AccessRequestFilter narrows a listing. Nil and empty mean everything.
type AccessRequestFilter struct {
	RequesterID *uuid.UUID
	Status      AccessRequestStatus
	// Decided keeps those an owner or admin approved or rejected, the last
	// decision first.
	Decided bool
}

// AccessRequestDecision is an approval or rejection to store.
type AccessRequestDecision struct {
	Status         AccessRequestStatus // approved or rejected
	ReviewedBy     uuid.UUID
	GrantExpiresAt *time.Time
	Reason         string
}

// AccessRequestStore is the persistence port for access requests. The
// database keeps one pending request per person per vault (migration 000021).
type AccessRequestStore interface {
	// Create inserts a pending request, or ErrAccessRequestDuplicate.
	Create(ctx context.Context, workspaceID, vaultID, requesterID uuid.UUID, message string) (AccessRequest, error)
	// CountSince counts the requester's requests created after since.
	CountSince(ctx context.Context, requesterID uuid.UUID, since time.Time) (int, error)
	// Get returns a request in the workspace, or ErrAccessRequestNotFound.
	Get(ctx context.Context, workspaceID, id uuid.UUID) (AccessRequest, error)
	// Decide moves a pending request to d.Status, or
	// ErrAccessRequestNotPending when it isn't pending (or doesn't exist).
	Decide(ctx context.Context, workspaceID, id uuid.UUID, d *AccessRequestDecision) error
	// Withdraw moves requesterID's pending request to withdrawn, or
	// ErrAccessRequestNotPending.
	Withdraw(ctx context.Context, workspaceID, id, requesterID uuid.UUID) error
	// List pages the workspace's requests, pending first.
	List(ctx context.Context, workspaceID uuid.UUID, f AccessRequestFilter, limit, offset int) (AccessRequestPage, error)
}

// AccessRequestEmailKind is which access request email to send.
type AccessRequestEmailKind string

// Access request emails.
const (
	AccessRequestEmailNew      AccessRequestEmailKind = "new"
	AccessRequestEmailApproved AccessRequestEmailKind = "approved"
	AccessRequestEmailRejected AccessRequestEmailKind = "rejected"
)

// AccessRequestEmail is one email about a request. It carries no text the
// requester wrote (ADR-040): admins read the message in the app. Names are
// the vault's and workspace's, set by the workspace's admins, and the
// reason an admin gave the requester.
type AccessRequestEmail struct {
	Kind           AccessRequestEmailKind
	To             string
	RequesterEmail string
	VaultID        uuid.UUID
	VaultName      string
	WorkspaceName  string
	ExpiresAt      *time.Time
	Reason         string
}

// AccessRequestMailer queues access request emails (the sealing outbox,
// ADR-040).
type AccessRequestMailer interface {
	SendAccessRequestEmail(ctx context.Context, e *AccessRequestEmail) error
}

// AccessRequestDeps are AccessRequestService's collaborators.
type AccessRequestDeps struct {
	Requests   AccessRequestStore
	Access     *VaultAccessService
	Workspaces *WorkspaceService
	Mailer     AccessRequestMailer
	// Notifications, when set, tells people in the app too, and says who
	// doesn't want the email (Slice 10.1).
	Notifications *NotificationService
	Audit         AuditRecorder
	Tx            Transactor
	Log           *zap.Logger
	Now           func() time.Time
}

// AccessRequestService runs access requests (Slice 3.2).
//
// Approving locks the requester's membership, then their grant (the
// membership-then-grant order of every access change, ADR-044 §6), then
// the request (its guarded update). Emails are queued after commit,
// and a failure to queue one is logged, never undoes the decision.
type AccessRequestService struct {
	d AccessRequestDeps
}

// NewAccessRequestService returns an AccessRequestService.
func NewAccessRequestService(d *AccessRequestDeps) *AccessRequestService {
	deps := *d
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Log == nil {
		deps.Log = zap.NewNop()
	}
	return &AccessRequestService{d: deps}
}

func checkRequestText(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > AccessRequestTextMaxLen {
		return "", ErrInvalidAccessRequestText
	}
	return s, nil
}

// Create asks for access to a vault the caller can't open.
func (s *AccessRequestService) Create(ctx context.Context, workspaceID, vaultID uuid.UUID, message string) (AccessRequest, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return AccessRequest{}, err
	}
	if message, err = checkRequestText(message); err != nil {
		return AccessRequest{}, err
	}
	canOpen, err := s.d.Access.d.Vaults.CanOpen(ctx, workspaceID, vaultID, a.UserID)
	if err != nil {
		return AccessRequest{}, err
	}
	if canOpen {
		return AccessRequest{}, ErrAccessRequestHasAccess
	}
	recent, err := s.d.Requests.CountSince(ctx, a.UserID, s.d.Now().Add(-time.Hour))
	if err != nil {
		return AccessRequest{}, err
	}
	if recent >= AccessRequestHourlyBudget {
		return AccessRequest{}, ErrAccessRequestRateLimited
	}
	var r AccessRequest
	var admins []Member
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		created, createErr := s.d.Requests.Create(ctx, workspaceID, vaultID, a.UserID, message)
		if createErr != nil {
			return createErr
		}
		if r, createErr = s.d.Requests.Get(ctx, workspaceID, created.ID); createErr != nil {
			return createErr
		}
		if recordErr := s.record(ctx, &r, a.UserID, AuditAccessRequested, map[string]any{metaMessage: r.Message}); recordErr != nil {
			return recordErr
		}
		if admins, createErr = s.d.Access.d.Grants.ListFullAccess(ctx, workspaceID); createErr != nil {
			return createErr
		}
		return s.d.Notifications.Notify(ctx, &NewNotification{
			Kind: NotifyAccessRequested, WorkspaceID: &r.WorkspaceID, ActorID: &r.RequesterID, SubjectID: &r.ID,
			Data: NotificationData{VaultID: &r.VaultID, VaultName: r.VaultName, RequestID: &r.ID},
		}, memberIDs(admins)...)
	})
	if err != nil {
		return AccessRequest{}, err
	}
	s.emailAdmins(ctx, &r, a.UserID, admins)
	return r, nil
}

// List returns the workspace's requests (owners and admins) or, for
// everyone else or with mine set, the caller's own.
func (s *AccessRequestService) List(ctx context.Context, workspaceID uuid.UUID, f AccessRequestFilter, mine bool, limit, offset int) (AccessRequestPage, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return AccessRequestPage{}, err
	}
	if f.Status != "" && !f.Status.Valid() {
		return AccessRequestPage{}, ErrInvalidAccessRequestStatus
	}
	if mine || !a.Role.Can(PermManageVaultAccess) {
		f.RequesterID = &a.UserID
	}
	return s.d.Requests.List(ctx, workspaceID, f, limit, offset)
}

// decide applies an approval or rejection to a pending request inside the
// caller's transaction and returns it as it now stands.
func (s *AccessRequestService) decide(ctx context.Context, workspaceID, id uuid.UUID, d *AccessRequestDecision) (AccessRequest, error) {
	if err := s.d.Requests.Decide(ctx, workspaceID, id, d); err != nil {
		if errors.Is(err, ErrAccessRequestNotPending) {
			// Tell "already decided" (409) from "no such request" (404).
			if _, getErr := s.d.Requests.Get(ctx, workspaceID, id); getErr != nil {
				return AccessRequest{}, getErr
			}
		}
		return AccessRequest{}, err
	}
	return s.d.Requests.Get(ctx, workspaceID, id)
}

// Approve grants the requester the vault, permanently (nil expiresAt) or
// until expiresAt, in the same transaction as the decision. Someone who
// already has access is approved without a second grant, and the request
// records the access they actually have, not the one asked for.
//
// The grant is made first and the decision stored after, so the request
// says what really happened. The guarded update still decides races: if
// another reviewer got there first, it fails and the whole approval,
// grant included, rolls back.
func (s *AccessRequestService) Approve(ctx context.Context, workspaceID, id uuid.UUID, expiresAt *time.Time) (AccessRequest, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return AccessRequest{}, err
	}
	if expiryErr := s.d.Access.checkExpiry(expiresAt); expiryErr != nil {
		return AccessRequest{}, expiryErr
	}
	var r AccessRequest
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		pending, txErr := s.d.Requests.Get(ctx, workspaceID, id)
		if txErr != nil {
			return txErr
		}
		if pending.Status != AccessRequestPending {
			return ErrAccessRequestNotPending
		}
		access, txErr := s.grantRequested(ctx, &pending, a.UserID, expiresAt)
		if txErr != nil {
			return txErr
		}
		if r, txErr = s.decide(ctx, workspaceID, id, &AccessRequestDecision{
			Status: AccessRequestApproved, ReviewedBy: a.UserID, GrantExpiresAt: access.expiresAt,
		}); txErr != nil {
			return txErr
		}
		if txErr := s.record(ctx, &r, a.UserID, AuditAccessApproved, map[string]any{
			metaExpiresAt: formatExpiry(access.expiresAt), "grantCreated": access.created,
		}); txErr != nil {
			return txErr
		}
		return s.notifyDecided(ctx, &r)
	})
	if err != nil {
		return AccessRequest{}, err
	}
	s.emailRequester(ctx, &r, a.UserID, AccessRequestEmailApproved)
	return r, nil
}

// requestedAccess is what approving gave the requester: whether a new grant
// was made, and when their access ends (nil: permanent, or full access).
type requestedAccess struct {
	created   bool
	expiresAt *time.Time
}

// grantRequested gives r's requester the vault. Their membership is locked
// first; someone who left is ErrAccessRequestRequesterGone. An owner or
// admin, or someone with a live grant, keeps the access they have.
func (s *AccessRequestService) grantRequested(ctx context.Context, r *AccessRequest, reviewer uuid.UUID, expiresAt *time.Time) (requestedAccess, error) {
	v, err := s.d.Access.d.Vaults.Get(ctx, r.WorkspaceID, r.VaultID)
	if err != nil {
		return requestedAccess{}, err
	}
	m, err := s.d.Access.lockMember(ctx, r.WorkspaceID, r.RequesterID)
	if errors.Is(err, ErrMemberNotFound) {
		return requestedAccess{}, ErrAccessRequestRequesterGone
	}
	if err != nil {
		return requestedAccess{}, err
	}
	if opensEveryVault(m.Role) {
		return requestedAccess{}, nil
	}
	requestID := r.ID
	_, err = s.d.Access.grantTo(ctx, &v, &m, reviewer, expiresAt, &requestID)
	switch {
	case errors.Is(err, ErrVaultGrantExists):
		existing, lockErr := s.d.Access.d.Grants.LockUnrevoked(ctx, r.VaultID, r.RequesterID)
		if lockErr != nil {
			return requestedAccess{}, lockErr
		}
		return requestedAccess{expiresAt: existing.ExpiresAt}, nil
	case err != nil:
		return requestedAccess{}, err
	}
	return requestedAccess{created: true, expiresAt: expiresAt}, nil
}

// Reject declines a pending request, with an optional reason the requester
// sees. One who has left the workspace since isn't told: it's no longer
// theirs to hear about.
func (s *AccessRequestService) Reject(ctx context.Context, workspaceID, id uuid.UUID, reason string) (AccessRequest, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return AccessRequest{}, err
	}
	if reason, err = checkRequestText(reason); err != nil {
		return AccessRequest{}, err
	}
	var r AccessRequest
	var gone bool
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		pending, txErr := s.d.Requests.Get(ctx, workspaceID, id)
		if txErr != nil {
			return txErr
		}
		// Locked before deciding, like Approve, so they can't leave meanwhile.
		_, txErr = s.d.Access.lockMember(ctx, workspaceID, pending.RequesterID)
		if gone = errors.Is(txErr, ErrMemberNotFound); txErr != nil && !gone {
			return txErr
		}
		if r, txErr = s.decide(ctx, workspaceID, id, &AccessRequestDecision{
			Status: AccessRequestRejected, ReviewedBy: a.UserID, Reason: reason,
		}); txErr != nil {
			return txErr
		}
		if txErr := s.record(ctx, &r, a.UserID, AuditAccessRejected, map[string]any{metaReason: reason}); txErr != nil {
			return txErr
		}
		if gone {
			return s.d.Notifications.Settle(ctx, NotifyAccessRequested, r.ID)
		}
		return s.notifyDecided(ctx, &r)
	})
	if err != nil {
		return AccessRequest{}, err
	}
	if !gone {
		s.emailRequester(ctx, &r, a.UserID, AccessRequestEmailRejected)
	}
	return r, nil
}

// Withdraw takes back the caller's own pending request. Someone else's is
// not found: a member's view of requests is their own.
func (s *AccessRequestService) Withdraw(ctx context.Context, workspaceID, id uuid.UUID) (AccessRequest, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return AccessRequest{}, err
	}
	var r AccessRequest
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if wErr := s.d.Requests.Withdraw(ctx, workspaceID, id, a.UserID); wErr != nil {
			if errors.Is(wErr, ErrAccessRequestNotPending) {
				existing, getErr := s.d.Requests.Get(ctx, workspaceID, id)
				if getErr != nil || existing.RequesterID != a.UserID {
					return ErrAccessRequestNotFound
				}
			}
			return wErr
		}
		var getErr error
		if r, getErr = s.d.Requests.Get(ctx, workspaceID, id); getErr != nil {
			return getErr
		}
		if recErr := s.record(ctx, &r, a.UserID, AuditAccessWithdrawn, nil); recErr != nil {
			return recErr
		}
		return s.d.Notifications.Settle(ctx, NotifyAccessRequested, r.ID)
	})
	return r, err
}

// metaMessage is the audit metadata key for a request's message, and
// metaVaultID for the vault an event is about.
const (
	metaMessage = "message"
	metaVaultID = "vaultId"
)

func (s *AccessRequestService) record(ctx context.Context, r *AccessRequest, actorID uuid.UUID, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta[metaVaultID] = r.VaultID.String()
	meta[metaUserID] = r.RequesterID.String()
	meta[metaEmail] = r.RequesterEmail
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: r.WorkspaceID, ActorID: actor(actorID), Action: action,
		ResourceType: ResourceAccessRequest, ResourceID: actor(r.ID), ResourceLabel: r.VaultName, Metadata: meta,
	})
}

// workspaceName is the workspace's name for an email, read as userID (who
// is a member, having just acted in it).
func (s *AccessRequestService) workspaceName(ctx context.Context, userID, workspaceID uuid.UUID) string {
	ws, err := s.d.Workspaces.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return ""
	}
	return ws.Name
}

// notifyDecided tells the requester in the app, and settles what the
// reviewers were told: there's nothing left to review.
func (s *AccessRequestService) notifyDecided(ctx context.Context, r *AccessRequest) error {
	if err := s.d.Notifications.Settle(ctx, NotifyAccessRequested, r.ID); err != nil {
		return err
	}
	return s.d.Notifications.Notify(ctx, &NewNotification{
		Kind: NotifyAccessDecided, WorkspaceID: &r.WorkspaceID, SubjectID: &r.ID,
		Data: NotificationData{
			VaultID: &r.VaultID, VaultName: r.VaultName, RequestID: &r.ID,
			Decision: string(r.Status), Reason: r.RejectionReason, ExpiresAt: r.GrantExpiresAt,
		},
	}, r.RequesterID)
}

// emailAdmins emails the workspace's owner and admins about a new request,
// but for those who turned that email off.
func (s *AccessRequestService) emailAdmins(ctx context.Context, r *AccessRequest, requesterID uuid.UUID, admins []Member) {
	muted := s.d.Notifications.MutedEmails(ctx, NotifyAccessRequested, memberIDs(admins)...)
	wsName := s.workspaceName(ctx, requesterID, r.WorkspaceID)
	for i := range admins {
		if muted[admins[i].UserID] {
			continue
		}
		s.send(ctx, &AccessRequestEmail{
			Kind: AccessRequestEmailNew, To: admins[i].Email, RequesterEmail: r.RequesterEmail,
			VaultID: r.VaultID, VaultName: r.VaultName, WorkspaceName: wsName,
		})
	}
}

// emailRequester emails the requester the decision, unless they turned that
// email off.
func (s *AccessRequestService) emailRequester(ctx context.Context, r *AccessRequest, reviewerID uuid.UUID, kind AccessRequestEmailKind) {
	if s.d.Notifications.MutedEmails(ctx, NotifyAccessDecided, r.RequesterID)[r.RequesterID] {
		return
	}
	s.send(ctx, &AccessRequestEmail{
		Kind: kind, To: r.RequesterEmail, RequesterEmail: r.RequesterEmail, VaultID: r.VaultID,
		VaultName: r.VaultName, WorkspaceName: s.workspaceName(ctx, reviewerID, r.WorkspaceID),
		ExpiresAt: r.GrantExpiresAt, Reason: r.RejectionReason,
	})
}

func (s *AccessRequestService) send(ctx context.Context, e *AccessRequestEmail) {
	if err := s.d.Mailer.SendAccessRequestEmail(ctx, e); err != nil {
		s.d.Log.Warn("access request: queue email", zap.String("kind", string(e.Kind)), zap.Error(err))
	}
}
