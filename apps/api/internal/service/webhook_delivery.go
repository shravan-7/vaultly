package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// webhookBackoff is the wait after each failed attempt; after the last one
// the delivery has failed. About 11 hours in all.
var webhookBackoff = []time.Duration{
	30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour,
}

const (
	// WebhookFailingLimit: a webhook that has had no success for this long
	// is turned off when a delivery runs out of attempts.
	WebhookFailingLimit = 3 * 24 * time.Hour
	// WebhookRetention is how long deliveries are kept.
	WebhookRetention = 30 * 24 * time.Hour

	// webhookSlots is how many deliveries a worker has on their way at once;
	// of those on their way anywhere, at most so many are one webhook's or
	// one workspace's, so receivers that hang take only their own share.
	webhookSlots        = 50
	webhookPerWebhook   = 5
	webhookPerWorkspace = 10
	// webhookLease outlasts an attempt (10 seconds) comfortably.
	webhookLease = 2 * time.Minute
	webhookPoll  = 2 * time.Second
)

// ClaimedDelivery is a delivery taken to be sent, with the audit entry it's
// about (its zero value for a test).
type ClaimedDelivery struct {
	ID, WebhookID uuid.UUID
	Test          bool
	Event         string
	Attempts      int
	CreatedAt     time.Time
	// Live: the webhook is still on.
	Live          bool
	WebhookName   string
	Format        WebhookFormat
	ConfigEnc     string
	URLVersion    int
	WorkspaceID   uuid.UUID
	WorkspaceName string
	Entry         AuditEntry
}

// webhookConfigError: the sealed URL can't be opened, e.g. its master key was
// dropped too soon.
const webhookConfigError = "Vaultly can't decrypt this webhook's URL. Whoever runs it should check VAULT_MASTER_KEY"

// WebhookResult is how an attempt went: a status and the response's first
// bytes, or why there was no response.
type WebhookResult struct {
	Status   int
	Body     string
	Error    string
	Duration time.Duration
}

// OK: any 2xx.
func (r *WebhookResult) OK() bool { return r.Status >= 200 && r.Status < 300 }

// WebhookAttempt is an attempt's outcome to store.
type WebhookAttempt struct {
	ID       uuid.UUID
	Attempts int
	Status   string
	NextAt   time.Time
	Result   WebhookResult
}

// WebhookClaim limits a claim: how many to take, how many may be on their
// way per webhook and per workspace, and for how long they're held.
type WebhookClaim struct {
	Batch, PerWebhook, PerWorkspace int
	Lease                           time.Duration
}

// WebhookDeliveryStore is the worker's side of the deliveries.
type WebhookDeliveryStore interface {
	Claim(ctx context.Context, c *WebhookClaim) ([]ClaimedDelivery, error)
	// LockForSettling holds the webhook until the transaction ends. Its URL
	// may have changed since the delivery was claimed.
	LockForSettling(ctx context.Context, webhookID uuid.UUID) (live bool, urlVersion int, err error)
	// Finish reports false if another worker has taken the delivery since.
	Finish(ctx context.Context, a *WebhookAttempt) (bool, error)
	ClearFailing(ctx context.Context, webhookID uuid.UUID) error
	// MarkFailing returns when the webhook began failing.
	MarkFailing(ctx context.Context, webhookID uuid.UUID) (time.Time, error)
	SetEnabled(ctx context.Context, id uuid.UUID, enabled bool, reason string) (bool, error)
	FailPending(ctx context.Context, id uuid.UUID, why string) error
	Purge(ctx context.Context, before time.Time) (deliveries, webhooks int64, err error)
}

// WebhookSender posts a request; *webhook.Sender satisfies it.
type WebhookSender interface {
	Send(ctx context.Context, url string, header map[string]string, body []byte) WebhookResult
}

// WebhookDisabledEmail tells an owner or admin a webhook was turned off.
type WebhookDisabledEmail struct {
	To            string
	WorkspaceName string
	WebhookID     uuid.UUID
	WebhookName   string
}

// WebhookDisabledMailer queues that email.
type WebhookDisabledMailer interface {
	SendWebhookDisabledEmail(ctx context.Context, e *WebhookDisabledEmail) error
}

// WorkspaceManagers lists a workspace's live owner and admins.
type WorkspaceManagers interface {
	ListFullAccess(ctx context.Context, workspaceID uuid.UUID) ([]Member, error)
}

// WebhookDispatcherDeps are the dispatcher's collaborators.
type WebhookDispatcherDeps struct {
	Store         WebhookDeliveryStore
	Sealer        ValueSealer
	Sender        WebhookSender
	Managers      WorkspaceManagers
	Tx            Transactor
	Audit         AuditRecorder
	Notifications *NotificationService
	Mailer        WebhookDisabledMailer
	// WebURL is the web app, which chat messages link to.
	WebURL string
	Log    *zap.Logger
}

// WebhookDispatcher sends queued deliveries, in the worker.
type WebhookDispatcher struct {
	d   WebhookDispatcherDeps
	now func() time.Time
}

// NewWebhookDispatcher wires the dispatcher.
func NewWebhookDispatcher(d *WebhookDispatcherDeps) *WebhookDispatcher {
	return &WebhookDispatcher{d: *d, now: time.Now}
}

// Run sends deliveries as they come due, until ctx ends. What is being sent
// then is finished first. A slot that frees up is filled at once, so a slow
// receiver holds up nothing but its own.
func (w *WebhookDispatcher) Run(ctx context.Context) {
	done := make(chan struct{}, webhookSlots)
	sending := 0
	defer func() {
		for ; sending > 0; sending-- {
			<-done
		}
	}()
	for ctx.Err() == nil {
		if sending < webhookSlots {
			batch, err := w.claim(ctx, webhookSlots-sending)
			if err != nil && ctx.Err() == nil {
				w.d.Log.Error("webhooks: claim deliveries", zap.Error(err))
			}
			for i := range batch {
				sending++
				go func() {
					defer func() { done <- struct{}{} }()
					w.attempt(ctx, &batch[i])
				}()
			}
		}
		select {
		case <-ctx.Done():
		case <-done:
			sending--
		case <-time.After(webhookPoll):
		}
	}
}

// DispatchDue sends one batch of due deliveries, waits for them, and returns
// how many there were.
func (w *WebhookDispatcher) DispatchDue(ctx context.Context) (int, error) {
	batch, err := w.claim(ctx, webhookSlots)
	if err != nil {
		return 0, err
	}
	var wg sync.WaitGroup
	for i := range batch {
		wg.Go(func() { w.attempt(ctx, &batch[i]) })
	}
	wg.Wait()
	return len(batch), nil
}

func (w *WebhookDispatcher) claim(ctx context.Context, n int) ([]ClaimedDelivery, error) {
	return w.d.Store.Claim(ctx, &WebhookClaim{
		Batch: n, PerWebhook: webhookPerWebhook, PerWorkspace: webhookPerWorkspace, Lease: webhookLease,
	})
}

// attempt sees a claimed delivery through, a shutdown included: it's
// bounded by the sender's timeout.
func (w *WebhookDispatcher) attempt(ctx context.Context, d *ClaimedDelivery) {
	if err := w.deliver(context.WithoutCancel(ctx), d); err != nil {
		// Its lease runs out and it's tried again.
		w.d.Log.Error("webhooks: deliver", zap.String("delivery", d.ID.String()), zap.Error(err))
	}
}

func (w *WebhookDispatcher) deliver(ctx context.Context, d *ClaimedDelivery) error {
	if !d.Live && !d.Test {
		// Queued by an event that raced with turning it off.
		_, err := w.d.Store.Finish(ctx, &WebhookAttempt{
			ID: d.ID, Attempts: d.Attempts, Status: WebhookFailed, NextAt: w.now(), Result: WebhookResult{Error: webhookOffError},
		})
		return err
	}
	res, err := w.send(ctx, d)
	if err != nil {
		return err
	}
	var told []Member
	err = w.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		var txErr error
		told, txErr = w.settle(ctx, d, &res)
		return txErr
	})
	if err != nil {
		return err
	}
	w.email(ctx, d, told)
	return nil
}

func (w *WebhookDispatcher) send(ctx context.Context, d *ClaimedDelivery) (WebhookResult, error) {
	c, err := openWebhookConfig(w.d.Sealer, d.WebhookID, d.ConfigEnc)
	if err != nil {
		// A failure like any other, or it would be tried forever.
		w.d.Log.Error("webhooks: open config", zap.String("webhook", d.WebhookID.String()), zap.Error(err))
		return WebhookResult{Error: webhookConfigError}, nil
	}
	if d.Format != WebhookJSON {
		body, chatErr := chatBody(d.Format, d, w.d.WebURL)
		if chatErr != nil {
			// A format from a later version, say. Recorded, or it would be
			// tried forever.
			w.d.Log.Error("webhooks: write message", zap.String("webhook", d.WebhookID.String()), zap.Error(chatErr))
			return WebhookResult{Error: "This version of Vaultly can't write the webhook's format."}, nil
		}
		return w.d.Sender.Send(ctx, c.URL, nil, body), nil
	}
	body, err := json.Marshal(webhookPayload(d))
	if err != nil {
		return WebhookResult{}, fmt.Errorf("encode payload: %w", err)
	}
	// The same event keeps its id through retries and redeliveries, so a
	// receiver can tell it has seen it.
	msgID := d.ID
	if !d.Test {
		msgID = d.Entry.ID
	}
	ts := strconv.FormatInt(w.now().Unix(), 10)
	sig, err := SignWebhook(c.Secret, msgID.String(), ts, body)
	if err != nil {
		return WebhookResult{}, err
	}
	return w.d.Sender.Send(ctx, c.URL, map[string]string{
		"webhook-id": msgID.String(), "webhook-timestamp": ts, "webhook-signature": sig,
	}, body), nil
}

// outcome is what an attempt makes of its delivery: delivered, failed for
// good, or pending until the next try. A test gets one try. gone: the
// receiver wants no more.
func (w *WebhookDispatcher) outcome(d *ClaimedDelivery, res *WebhookResult, live, gone bool) WebhookAttempt {
	a := WebhookAttempt{ID: d.ID, Attempts: d.Attempts, Status: WebhookFailed, NextAt: w.now(), Result: *res}
	switch {
	case res.OK():
		a.Status = WebhookDelivered
	case !d.Test && live && !gone && d.Attempts <= len(webhookBackoff):
		a.Status = WebhookPending
		a.NextAt = w.now().Add(jitter(webhookBackoff[d.Attempts-1]))
	}
	return a
}

// settle records an attempt inside the caller's transaction, turning the
// webhook off if it's time. It returns who to email about that.
func (w *WebhookDispatcher) settle(ctx context.Context, d *ClaimedDelivery, res *WebhookResult) ([]Member, error) {
	live, urlVersion, err := w.d.Store.LockForSettling(ctx, d.WebhookID)
	if err != nil {
		return nil, err
	}
	// An answer from a URL since replaced says nothing about the new one.
	current := urlVersion == d.URLVersion
	gone := current && res.Status == http.StatusGone
	a := w.outcome(d, res, live, gone)
	ok, err := w.d.Store.Finish(ctx, &a)
	if err != nil || !ok || d.Test || !current || !live {
		return nil, err
	}
	if res.OK() {
		return nil, w.d.Store.ClearFailing(ctx, d.WebhookID)
	}
	if gone {
		return w.turnOff(ctx, d, WebhookDisabledGone)
	}
	return w.markFailing(ctx, d, a.Status == WebhookFailed)
}

// markFailing records a failure; the last of a delivery's turns the webhook
// off if nothing has succeeded for WebhookFailingLimit.
func (w *WebhookDispatcher) markFailing(ctx context.Context, d *ClaimedDelivery, final bool) ([]Member, error) {
	since, err := w.d.Store.MarkFailing(ctx, d.WebhookID)
	if err != nil || !final || w.now().Sub(since) < WebhookFailingLimit {
		return nil, err
	}
	return w.turnOff(ctx, d, WebhookDisabledFailing)
}

// turnOff disables the webhook, records it and notifies the workspace's
// owner and admins, inside the caller's transaction.
func (w *WebhookDispatcher) turnOff(ctx context.Context, d *ClaimedDelivery, reason string) ([]Member, error) {
	changed, err := w.d.Store.SetEnabled(ctx, d.WebhookID, false, reason)
	if err != nil || !changed {
		return nil, err
	}
	if dropErr := w.d.Store.FailPending(ctx, d.WebhookID, webhookOffError); dropErr != nil {
		return nil, dropErr
	}
	if auditErr := w.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: d.WorkspaceID, Action: AuditWebhookDisabled,
		ResourceType: ResourceWebhook, ResourceID: &d.WebhookID, ResourceLabel: d.WebhookName,
		Metadata: map[string]any{metaReason: reason},
	}); auditErr != nil {
		return nil, auditErr
	}
	managers, err := w.d.Managers.ListFullAccess(ctx, d.WorkspaceID)
	if err != nil {
		return nil, err
	}
	return managers, w.d.Notifications.Notify(ctx, &NewNotification{
		Kind: NotifyWebhookDisabled, WorkspaceID: &d.WorkspaceID, SubjectID: &d.WebhookID,
		Data: NotificationData{WebhookID: &d.WebhookID, WebhookName: d.WebhookName},
	}, memberIDs(managers)...)
}

// email tells people a webhook was turned off, but for those who turned
// that email off. A failure is logged: the app tells them too.
func (w *WebhookDispatcher) email(ctx context.Context, d *ClaimedDelivery, to []Member) {
	if len(to) == 0 || w.d.Mailer == nil {
		return
	}
	muted := w.d.Notifications.MutedEmails(ctx, NotifyWebhookDisabled, memberIDs(to)...)
	for i := range to {
		if muted[to[i].UserID] {
			continue
		}
		if err := w.d.Mailer.SendWebhookDisabledEmail(ctx, &WebhookDisabledEmail{
			To: to[i].Email, WorkspaceName: d.WorkspaceName, WebhookID: d.WebhookID, WebhookName: d.WebhookName,
		}); err != nil {
			w.d.Log.Warn("webhooks: queue email", zap.Error(err))
		}
	}
}

// PurgeWebhookDeliveries deletes the deliveries, and the webhooks deleted,
// more than WebhookRetention ago (the worker's maintenance job).
func (w *WebhookDispatcher) PurgeWebhookDeliveries(ctx context.Context) error {
	deliveries, webhooks, err := w.d.Store.Purge(ctx, w.now().Add(-WebhookRetention))
	if err != nil {
		return err
	}
	w.d.Log.Info("purged webhook deliveries", zap.Int64("deliveries", deliveries), zap.Int64("webhooks", webhooks))
	return nil
}

// jitter spreads retries by up to a fifth either way, so deliveries that
// failed together don't all come back together.
func jitter(d time.Duration) time.Duration {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(d)*2/5+1))
	if err != nil {
		return d
	}
	return d - d/5 + time.Duration(n.Int64())
}

// SignWebhook is the webhook-signature header of the Standard Webhooks
// specification: HMAC-SHA256 over "id.timestamp.body" with the secret's
// bytes.
func SignWebhook(secret, id, timestamp string, body []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, webhookSecretPrefix))
	if err != nil {
		return "", fmt.Errorf("decode webhook secret: %w", err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// WebhookPayload is the body of a delivery: what the audit log says, which
// never includes a secret's value.
type WebhookPayload struct {
	Type      string             `json:"type"`
	Timestamp string             `json:"timestamp"`
	Data      WebhookPayloadData `json:"data"`
}

// WebhookPayloadData is the event. Actor is null for the system, and only
// workspace is set in a test.
type WebhookPayloadData struct {
	ID        string           `json:"id,omitempty"`
	Workspace WebhookNamed     `json:"workspace"`
	Actor     *WebhookActor    `json:"actor"`
	Resource  *WebhookResource `json:"resource"`
	IPAddress string           `json:"ipAddress,omitempty"`
	Metadata  json.RawMessage  `json:"metadata,omitempty"`
}

// WebhookNamed is something with an id and a name.
type WebhookNamed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WebhookActor is who did it. ID is empty for someone without an account.
type WebhookActor struct {
	ID    string `json:"id,omitempty"`
	Email string `json:"email"`
}

// WebhookResource is what it was done to.
type WebhookResource struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Label string `json:"label,omitempty"`
}

func webhookPayload(d *ClaimedDelivery) WebhookPayload {
	p := WebhookPayload{
		Type: d.Event, Timestamp: d.CreatedAt.UTC().Format(time.RFC3339),
		Data: WebhookPayloadData{Workspace: WebhookNamed{ID: d.WorkspaceID.String(), Name: d.WorkspaceName}},
	}
	if d.Test {
		return p
	}
	e := &d.Entry
	p.Timestamp = e.CreatedAt.UTC().Format(time.RFC3339Nano)
	p.Data.ID = e.ID.String()
	p.Data.IPAddress = e.IPAddress
	p.Data.Metadata = e.Metadata
	p.Data.Resource = &WebhookResource{Type: e.ResourceType, Label: e.ResourceLabel}
	if e.ResourceID != nil {
		p.Data.Resource.ID = e.ResourceID.String()
	}
	if e.ActorID != nil {
		p.Data.Actor = &WebhookActor{ID: e.ActorID.String(), Email: e.ActorEmail}
	} else if e.ActorEmail != "" && e.ActorEmail != systemActor {
		p.Data.Actor = &WebhookActor{Email: e.ActorEmail}
	}
	return p
}
