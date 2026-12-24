package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// Live updates (Slice 10.5, ADR-077). A change tells the browsers it may
// concern that something changed, by topic; they load it again through the
// API, which decides what each may see. So an event names no vault, secret
// or person.

// Live topics: what a page shows, not what was done.
const (
	LiveSecrets         = "secrets"
	LiveVaults          = "vaults"
	LiveAccess          = "access"
	LiveAccessRequests  = "access-requests"
	LiveShareLinks      = "share-links"
	LiveMembers         = "members"
	LiveWorkspace       = "workspace"
	LiveServiceAccounts = "service-accounts"
	LiveWebhooks        = "webhooks"
	LiveAudit           = "audit"
	LiveNotifications   = "notifications"
)

// LiveEvent goes to the streams of Users, if there are any, else to those
// in Workspace; with both, to those users' streams in that workspace.
type LiveEvent struct {
	Workspace *uuid.UUID  `json:"workspace,omitempty"`
	Users     []uuid.UUID `json:"users,omitempty"`
	Topics    []string    `json:"topics,omitempty"`
	// ManagerTopics are for owners and admins only.
	ManagerTopics []string `json:"managerTopics,omitempty"`
	// Close ends the streams: what they may see has changed. The browser
	// opens another, which goes through every check a request does.
	Close bool `json:"close,omitempty"`
}

// LivePublisher sends an event to every API instance. It never blocks or
// fails: a lost event means the page is updated by its next poll.
type LivePublisher interface {
	Publish(e *LiveEvent)
}

type afterCommitKey struct{}

// WithAfterCommit returns a context on which AfterCommit collects, and what
// runs the collected functions. For Transactor implementations.
func WithAfterCommit(ctx context.Context) (withHooks context.Context, run func()) {
	c := &commitHooks{published: map[string]bool{}}
	return context.WithValue(ctx, afterCommitKey{}, c), func() {
		for _, fn := range c.fns {
			fn()
		}
	}
}

type commitHooks struct {
	fns []func()
	// published are the live events among them: one that ends a thousand
	// share links says so once.
	published map[string]bool
}

// AfterCommit runs fn once ctx's transaction has committed, never if it
// rolls back; at once outside of one.
func AfterCommit(ctx context.Context, fn func()) {
	if c, ok := ctx.Value(afterCommitKey{}).(*commitHooks); ok {
		c.fns = append(c.fns, fn)
		return
	}
	fn()
}

func publishAfterCommit(ctx context.Context, p LivePublisher, e *LiveEvent) {
	if p == nil {
		return
	}
	if c, ok := ctx.Value(afterCommitKey{}).(*commitHooks); ok {
		if key, err := json.Marshal(e); err == nil {
			if c.published[string(key)] {
				return
			}
			c.published[string(key)] = true
		}
	}
	AfterCommit(ctx, func() { p.Publish(e) })
}

// liveAudit publishes what each recorded event changed.
type liveAudit struct {
	AuditRecorder
	live LivePublisher
}

// NewLiveAudit returns a recorder that also publishes each event it records.
// Everything that changes a workspace is recorded, so nothing else has to
// remember to.
func NewLiveAudit(rec AuditRecorder, live LivePublisher) AuditRecorder {
	return &liveAudit{AuditRecorder: rec, live: live}
}

func (a *liveAudit) Record(ctx context.Context, e *AuditEvent) error {
	if err := a.AuditRecorder.Record(ctx, e); err != nil {
		return err
	}
	workspace := e.WorkspaceID
	topics, managerTopics := liveTopics(e.Action)
	publishAfterCommit(ctx, a.live, &LiveEvent{Workspace: &workspace, Topics: topics, ManagerTopics: managerTopics})
	switch e.Action {
	case AuditMemberRemoved, AuditMemberLeft, AuditMemberRoleChanged:
		if e.ResourceID != nil {
			publishAfterCommit(ctx, a.live, &LiveEvent{Workspace: &workspace, Users: []uuid.UUID{*e.ResourceID}, Close: true})
			return nil
		}
		fallthrough
	case AuditOwnershipTransferred, AuditWorkspaceDeleted, AuditWorkspaceIPAllowlistChanged:
		publishAfterCommit(ctx, a.live, &LiveEvent{Workspace: &workspace, Close: true})
	}
	return nil
}

// liveReads are recorded but change nothing: only the audit log shows them.
var liveReads = map[string]bool{
	AuditSecretViewed: true, AuditSecretVersionViewed: true, AuditSecretVersionsCompared: true, AuditSecretExpiryWarned: true, AuditSecretRotationDue: true, AuditSecretHealthChecked: true,
	AuditVaultAccessExported: true, AuditShareLinkUnlockFailed: true,
}

// livePrefixes maps an action to its topic by the first prefix that fits.
var livePrefixes = [][2]string{
	{"secret.", LiveSecrets},
	{"vault.access_", LiveAccess},
	{"group.", LiveAccess},
	{"vault.", LiveVaults},
	{"access.", LiveAccessRequests},
	{"share_link.", LiveShareLinks},
	{"secret_request.", LiveShareLinks},
	{"member.", LiveMembers},
	{"user.", LiveMembers},
	{AuditOwnershipTransferred, LiveMembers},
	{"workspace.", LiveWorkspace},
}

// liveManagerPrefixes are what only owners and admins see.
var liveManagerPrefixes = [][2]string{
	{"service_account.", LiveServiceAccounts},
	{"webhook.", LiveWebhooks},
}

func liveTopics(action string) (topics, managerTopics []string) {
	managerTopics = []string{LiveAudit}
	if liveReads[action] {
		return nil, managerTopics
	}
	for i := range livePrefixes {
		if strings.HasPrefix(action, livePrefixes[i][0]) {
			return []string{livePrefixes[i][1]}, managerTopics
		}
	}
	for i := range liveManagerPrefixes {
		if strings.HasPrefix(action, liveManagerPrefixes[i][0]) {
			managerTopics = append(managerTopics, liveManagerPrefixes[i][1])
		}
	}
	return nil, managerTopics
}
