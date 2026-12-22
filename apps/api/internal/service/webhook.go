package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Webhooks (Slice 10.2, ADR-074): a workspace's audit events, sent to a URL
// its owner and admins choose. The database queues a delivery with each
// audit entry (migration 000045); the worker sends them (webhook_delivery.go).

// Audit actions for webhooks.
const (
	AuditWebhookCreated       = "webhook.created"
	AuditWebhookUpdated       = "webhook.updated"
	AuditWebhookDeleted       = "webhook.deleted"
	AuditWebhookSecretRotated = "webhook.secret_rotated"
	// AuditWebhookDisabled is the system event for a webhook turned off
	// because it kept failing.
	AuditWebhookDisabled = "webhook.disabled"

	// ResourceWebhook is the audit resource type.
	ResourceWebhook = "webhook"
)

// WebhookTestEvent is the type of a test delivery.
const WebhookTestEvent = "webhook.test"

// Limits.
const (
	WebhookNameMax       = 100
	WebhookURLMax        = 2048
	WebhookMaxPerSpace   = 20
	WebhookDeliveryShown = 50
	webhookSecretBytes   = 32
	webhookSecretPrefix  = "whsec_"
)

// Why the worker turned a webhook off.
const (
	WebhookDisabledFailing = "failing"
	WebhookDisabledGone    = "gone"
)

var (
	// ErrWebhookNotFound: no webhook with that id here.
	ErrWebhookNotFound = errors.New("webhook not found")
	// ErrWebhookName: the name is empty or too long.
	ErrWebhookName = errors.New("invalid webhook name")
	// ErrWebhookURL: not an absolute https URL.
	ErrWebhookURL = errors.New("invalid webhook url")
	// ErrWebhookAddress: the URL names an address webhooks may not reach.
	ErrWebhookAddress = errors.New("webhook address not allowed")
	// ErrWebhookEvents: no events, or one that doesn't exist.
	ErrWebhookEvents = errors.New("invalid webhook events")
	// ErrWebhookFormat: not a format there is.
	ErrWebhookFormat = errors.New("invalid webhook format")
	// ErrWebhookUnsigned: a chat webhook has no signing secret.
	ErrWebhookUnsigned = errors.New("webhook is not signed")
	// ErrWebhookLimit: the workspace has WebhookMaxPerSpace.
	ErrWebhookLimit = errors.New("too many webhooks")
	// ErrWebhookDeliveryNotFound: no such delivery of this webhook.
	ErrWebhookDeliveryNotFound = errors.New("webhook delivery not found")
	// ErrWebhookDeliveryPending: it's still being delivered.
	ErrWebhookDeliveryPending = errors.New("webhook delivery pending")
	// ErrWebhookOff: the webhook is turned off.
	ErrWebhookOff = errors.New("webhook is off")
)

// Webhook is a webhook as its page shows it: its URL's host, never the
// rest (a chat webhook's URL is a credential) or the signing secret.
type Webhook struct {
	ID             uuid.UUID
	WorkspaceID    uuid.UUID
	Name           string
	Format         WebhookFormat
	Host           string
	Events         []string
	Enabled        bool
	DisabledReason string
	FailingSince   *time.Time
	CreatedAt      time.Time
	CreatedByName  string
	// LastStatus is how the newest delivery went, "" without one.
	LastStatus string
	LastAt     *time.Time
	configEnc  string
}

// WithConfig returns w holding its sealed config, for the store.
func (w Webhook) WithConfig(enc string) Webhook { //nolint:gocritic // a value on purpose: it returns a changed copy
	w.configEnc = enc
	return w
}

// WebhookRow is a webhook to insert or update.
type WebhookRow struct {
	ID, WorkspaceID uuid.UUID
	Name, Host      string
	Format          WebhookFormat // set once, by Create
	ConfigEnc       string
	Events          []string
	CreatedBy       uuid.UUID
	// URLChanged: ConfigEnc holds another URL than before (Update).
	URLChanged bool
}

// Delivery statuses.
const (
	WebhookPending   = "pending"
	WebhookDelivered = "delivered"
	WebhookFailed    = "failed"
)

// WebhookDelivery is one event on its way to one webhook.
type WebhookDelivery struct {
	ID             uuid.UUID
	Event          string
	Test           bool
	Status         string
	Attempts       int
	NextAttemptAt  time.Time
	LastAttemptAt  *time.Time
	ResponseStatus *int
	ResponseBody   string
	Error          string
	DurationMS     *int
	CreatedAt      time.Time
}

// WebhookStore persists webhooks. Writes enlist in the caller's
// transaction (RunInTx).
type WebhookStore interface {
	List(ctx context.Context, workspaceID uuid.UUID) ([]Webhook, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Webhook, error)
	// CountForCreate counts the workspace's webhooks and holds others off
	// adding one until the transaction ends.
	CountForCreate(ctx context.Context, workspaceID uuid.UUID) (int, error)
	Create(ctx context.Context, w *WebhookRow) error
	// Lock holds a webhook until the transaction ends.
	Lock(ctx context.Context, workspaceID, id uuid.UUID) error
	Update(ctx context.Context, w *WebhookRow) error
	// SetEnabled reports false if it already was.
	SetEnabled(ctx context.Context, id uuid.UUID, enabled bool, reason string) (bool, error)
	Delete(ctx context.Context, id uuid.UUID) error
	// FailPending ends what's still queued for a webhook.
	FailPending(ctx context.Context, id uuid.UUID, why string) error
	QueueTest(ctx context.Context, id uuid.UUID) (WebhookDelivery, error)
	ListDeliveries(ctx context.Context, id uuid.UUID, limit int) ([]WebhookDelivery, error)
	GetDelivery(ctx context.Context, webhookID, id uuid.UUID) (WebhookDelivery, error)
	// Retry reports false for a delivery that's still pending.
	Retry(ctx context.Context, webhookID, id uuid.UUID) (bool, error)
}

// ValueSealer seals and opens values with the master key.
type ValueSealer interface {
	Seal(plaintext, associatedData []byte) (string, error)
	Open(encoded string, associatedData []byte) ([]byte, error)
}

// webhookConfig is what's sealed in config_enc.
type webhookConfig struct {
	URL    string `json:"url"`
	Secret string `json:"secret"`
}

func webhookAAD(id uuid.UUID) []byte { return []byte("vaultly/webhook/v1/" + id.String()) }

func sealWebhookConfig(s ValueSealer, id uuid.UUID, c webhookConfig) (string, error) {
	raw, err := json.Marshal(c) //nolint:gosec // G117: sealed before it goes anywhere
	if err != nil {
		return "", err
	}
	return s.Seal(raw, webhookAAD(id))
}

func openWebhookConfig(s ValueSealer, id uuid.UUID, enc string) (webhookConfig, error) {
	raw, err := s.Open(enc, webhookAAD(id))
	if err != nil {
		return webhookConfig{}, fmt.Errorf("open webhook config: %w", err)
	}
	var c webhookConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return webhookConfig{}, fmt.Errorf("decode webhook config: %w", err)
	}
	return c, nil
}

// WebhookAddressPolicy says which addresses webhooks may reach;
// webhook.Policy satisfies it.
type WebhookAddressPolicy interface {
	Permits(addr netip.Addr, https bool) bool
}

// WebhookDeps are the service's collaborators.
type WebhookDeps struct {
	Store  WebhookStore
	Sealer ValueSealer
	Policy WebhookAddressPolicy
	// AllowHTTP: the operator allows some private networks, which http
	// URLs may name. The sender still refuses http to anywhere else.
	AllowHTTP bool
	Tx        Transactor
	Audit     AuditRecorder
}

// WebhookService manages webhooks. Owners and admins do it, only as people.
type WebhookService struct {
	d WebhookDeps
}

// NewWebhookService wires the service.
func NewWebhookService(d *WebhookDeps) *WebhookService { return &WebhookService{d: *d} }

// List returns the workspace's webhooks.
func (s *WebhookService) List(ctx context.Context, workspaceID uuid.UUID) ([]Webhook, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return nil, err
	}
	return s.d.Store.List(ctx, workspaceID)
}

// WebhookDetail is a webhook with its latest deliveries.
type WebhookDetail struct {
	Webhook
	Deliveries []WebhookDelivery
}

// Get returns one webhook and its latest deliveries.
func (s *WebhookService) Get(ctx context.Context, workspaceID, id uuid.UUID) (WebhookDetail, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return WebhookDetail{}, err
	}
	w, err := s.d.Store.Get(ctx, workspaceID, id)
	if err != nil {
		return WebhookDetail{}, err
	}
	deliveries, err := s.d.Store.ListDeliveries(ctx, id, WebhookDeliveryShown)
	if err != nil {
		return WebhookDetail{}, err
	}
	return WebhookDetail{Webhook: w, Deliveries: deliveries}, nil
}

// NewWebhook is a webhook someone asks for.
type NewWebhook struct {
	Name, URL string
	// Format is WebhookJSON when empty.
	Format WebhookFormat
	Events []string
}

// CreatedWebhook is a new webhook and, this once, its signing secret (""
// for a chat webhook, which has none).
type CreatedWebhook struct {
	Webhook
	Secret string
}

// Create adds a webhook, on from the start.
func (s *WebhookService) Create(ctx context.Context, workspaceID uuid.UUID, in *NewWebhook) (CreatedWebhook, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return CreatedWebhook{}, err
	}
	name, err := cleanName(in.Name, WebhookNameMax, ErrWebhookName)
	if err != nil {
		return CreatedWebhook{}, err
	}
	host, err := s.checkURL(in.URL)
	if err != nil {
		return CreatedWebhook{}, err
	}
	events, err := checkWebhookEvents(in.Events)
	if err != nil {
		return CreatedWebhook{}, err
	}
	format, secret, err := webhookFormatAndSecret(in.Format)
	if err != nil {
		return CreatedWebhook{}, err
	}
	id := uuid.New()
	enc, err := sealWebhookConfig(s.d.Sealer, id, webhookConfig{URL: in.URL, Secret: secret})
	if err != nil {
		return CreatedWebhook{}, err
	}
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		n, txErr := s.d.Store.CountForCreate(ctx, workspaceID)
		if txErr != nil {
			return txErr
		}
		if n >= WebhookMaxPerSpace {
			return ErrWebhookLimit
		}
		if createErr := s.d.Store.Create(ctx, &WebhookRow{
			ID: id, WorkspaceID: workspaceID, Name: name, Format: format, Host: host, ConfigEnc: enc, Events: events, CreatedBy: a.UserID,
		}); createErr != nil {
			return createErr
		}
		return s.record(ctx, workspaceID, a.UserID, id, name, AuditWebhookCreated,
			map[string]any{metaFormat: string(format), "host": host, "events": events})
	})
	if err != nil {
		return CreatedWebhook{}, err
	}
	w, err := s.d.Store.Get(ctx, workspaceID, id)
	return CreatedWebhook{Webhook: w, Secret: secret}, err
}

// webhookFormatAndSecret checks a format and makes its signing secret, if it
// has one.
func webhookFormatAndSecret(f WebhookFormat) (format WebhookFormat, secret string, err error) {
	if f == "" {
		f = WebhookJSON
	}
	if !f.valid() {
		return "", "", ErrWebhookFormat
	}
	if f != WebhookJSON {
		return f, "", nil
	}
	secret, err = newWebhookSecret()
	return f, secret, err
}

// WebhookUpdate changes what isn't nil.
type WebhookUpdate struct {
	Name, URL *string
	Events    []string
	Enabled   *bool
}

// Update changes a webhook. Turning it off drops what was still queued;
// turning it on starts with the next event.
func (s *WebhookService) Update(ctx context.Context, workspaceID, id uuid.UUID, in *WebhookUpdate) (Webhook, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return Webhook{}, err
	}
	if checkErr := s.checkUpdate(in); checkErr != nil {
		return Webhook{}, checkErr
	}
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		w, lockErr := s.lock(ctx, workspaceID, id)
		if lockErr != nil {
			return lockErr
		}
		return s.apply(ctx, a.UserID, &w, in)
	})
	if err != nil {
		return Webhook{}, err
	}
	return s.d.Store.Get(ctx, workspaceID, id)
}

// checkUpdate validates and normalizes in.
func (s *WebhookService) checkUpdate(in *WebhookUpdate) error {
	if in.Name != nil {
		name, err := cleanName(*in.Name, WebhookNameMax, ErrWebhookName)
		if err != nil {
			return err
		}
		in.Name = &name
	}
	if in.URL != nil {
		if _, err := s.checkURL(*in.URL); err != nil {
			return err
		}
	}
	if in.Events != nil {
		events, err := checkWebhookEvents(in.Events)
		if err != nil {
			return err
		}
		in.Events = events
	}
	return nil
}

func (s *WebhookService) lock(ctx context.Context, workspaceID, id uuid.UUID) (Webhook, error) {
	if err := s.d.Store.Lock(ctx, workspaceID, id); err != nil {
		return Webhook{}, err
	}
	return s.d.Store.Get(ctx, workspaceID, id)
}

// apply makes a checked update inside the caller's transaction, and records
// it if anything changed.
func (s *WebhookService) apply(ctx context.Context, actorID uuid.UUID, w *Webhook, in *WebhookUpdate) error {
	row := WebhookRow{ID: w.ID, WorkspaceID: w.WorkspaceID, Name: w.Name, Host: w.Host, ConfigEnc: w.configEnc, Events: w.Events}
	changes := map[string]any{}
	if in.Name != nil && *in.Name != w.Name {
		row.Name = *in.Name
		changes["previousName"] = w.Name
	}
	if in.Events != nil && !slices.Equal(in.Events, w.Events) {
		row.Events = in.Events
		changes["events"] = in.Events
	}
	if in.URL != nil {
		if err := s.changeURL(w, &row, *in.URL, changes); err != nil {
			return err
		}
	}
	if len(changes) > 0 {
		if err := s.d.Store.Update(ctx, &row); err != nil {
			return err
		}
	}
	if in.Enabled != nil {
		if err := s.switchTo(ctx, w.ID, *in.Enabled, changes); err != nil {
			return err
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return s.record(ctx, w.WorkspaceID, actorID, w.ID, row.Name, AuditWebhookUpdated, changes)
}

func (s *WebhookService) changeURL(w *Webhook, row *WebhookRow, rawURL string, changes map[string]any) error {
	c, err := openWebhookConfig(s.d.Sealer, w.ID, w.configEnc)
	if err != nil {
		return err
	}
	if c.URL == rawURL {
		return nil
	}
	c.URL = rawURL
	if row.ConfigEnc, err = sealWebhookConfig(s.d.Sealer, w.ID, c); err != nil {
		return err
	}
	if row.Host, err = s.checkURL(rawURL); err != nil {
		return err
	}
	row.URLChanged = true
	// The host, never the URL: the audit log is read by more people than
	// may see a credential.
	changes["host"], changes["previousHost"] = row.Host, w.Host
	return nil
}

func (s *WebhookService) switchTo(ctx context.Context, id uuid.UUID, on bool, changes map[string]any) error {
	changed, err := s.d.Store.SetEnabled(ctx, id, on, "")
	if err != nil || !changed {
		return err
	}
	changes["enabled"] = on
	if on {
		return nil
	}
	return s.d.Store.FailPending(ctx, id, webhookOffError)
}

// webhookOffError is the error on deliveries dropped by turning one off.
const webhookOffError = "Stopped: the webhook was turned off"

// Delete removes a webhook and what was still queued for it.
func (s *WebhookService) Delete(ctx context.Context, workspaceID, id uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return err
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		w, lockErr := s.lock(ctx, workspaceID, id)
		if lockErr != nil {
			return lockErr
		}
		if deleteErr := s.d.Store.Delete(ctx, id); deleteErr != nil {
			return deleteErr
		}
		if failErr := s.d.Store.FailPending(ctx, id, webhookOffError); failErr != nil {
			return failErr
		}
		return s.record(ctx, workspaceID, a.UserID, id, w.Name, AuditWebhookDeleted, map[string]any{"host": w.Host})
	})
}

// RotateSecret replaces the signing secret and returns the new one, this
// once. The old one signs nothing from here on.
func (s *WebhookService) RotateSecret(ctx context.Context, workspaceID, id uuid.UUID) (string, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return "", err
	}
	secret, err := newWebhookSecret()
	if err != nil {
		return "", err
	}
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		w, lockErr := s.lock(ctx, workspaceID, id)
		if lockErr != nil {
			return lockErr
		}
		if w.Format != WebhookJSON {
			return ErrWebhookUnsigned
		}
		c, openErr := openWebhookConfig(s.d.Sealer, id, w.configEnc)
		if openErr != nil {
			return openErr
		}
		c.Secret = secret
		enc, sealErr := sealWebhookConfig(s.d.Sealer, id, c)
		if sealErr != nil {
			return sealErr
		}
		if updateErr := s.d.Store.Update(ctx, &WebhookRow{
			ID: id, WorkspaceID: workspaceID, Name: w.Name, Host: w.Host, ConfigEnc: enc, Events: w.Events,
		}); updateErr != nil {
			return updateErr
		}
		return s.record(ctx, workspaceID, a.UserID, id, w.Name, AuditWebhookSecretRotated, nil)
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// Test queues a test delivery: one attempt, whether or not the webhook is
// on, that doesn't count towards turning it off.
func (s *WebhookService) Test(ctx context.Context, workspaceID, id uuid.UUID) (WebhookDelivery, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return WebhookDelivery{}, err
	}
	if _, err := s.d.Store.Get(ctx, workspaceID, id); err != nil {
		return WebhookDelivery{}, err
	}
	return s.d.Store.QueueTest(ctx, id)
}

// Redeliver sends a finished delivery again, from its first attempt.
func (s *WebhookService) Redeliver(ctx context.Context, workspaceID, id, deliveryID uuid.UUID) (WebhookDelivery, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return WebhookDelivery{}, err
	}
	w, err := s.d.Store.Get(ctx, workspaceID, id)
	if err != nil {
		return WebhookDelivery{}, err
	}
	d, err := s.d.Store.GetDelivery(ctx, id, deliveryID)
	if err != nil {
		return WebhookDelivery{}, err
	}
	if !w.Enabled && !d.Test {
		return WebhookDelivery{}, ErrWebhookOff
	}
	ok, err := s.d.Store.Retry(ctx, id, deliveryID)
	if err != nil {
		return WebhookDelivery{}, err
	}
	if !ok {
		return WebhookDelivery{}, ErrWebhookDeliveryPending
	}
	return s.d.Store.GetDelivery(ctx, id, deliveryID)
}

func (s *WebhookService) record(ctx context.Context, workspaceID, actorID, id uuid.UUID, name, action string, meta map[string]any) error {
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(actorID), Action: action,
		ResourceType: ResourceWebhook, ResourceID: actor(id), ResourceLabel: name, Metadata: meta,
	})
}

// checkURL accepts an absolute https URL (http where the operator allows
// private networks) without credentials, and returns its host. What a name
// resolves to is checked when it's sent; an address written out is checked
// here too, to say so at once.
func (s *WebhookService) checkURL(raw string) (string, error) {
	if len(raw) > WebhookURLMax || strings.TrimSpace(raw) != raw {
		return "", ErrWebhookURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", ErrWebhookURL
	}
	https := u.Scheme == "https"
	if !https && (u.Scheme != "http" || !s.d.AllowHTTP) {
		return "", ErrWebhookURL
	}
	if addr, addrErr := netip.ParseAddr(u.Hostname()); addrErr == nil && !s.d.Policy.Permits(addr, https) {
		return "", ErrWebhookAddress
	}
	return u.Host, nil
}

// checkWebhookEvents returns the events in the viewer's order, once each.
func checkWebhookEvents(in []string) ([]string, error) {
	for _, e := range in {
		if !slices.Contains(AuditActions, e) {
			return nil, ErrWebhookEvents
		}
	}
	var out []string
	for _, e := range AuditActions {
		if slices.Contains(in, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, ErrWebhookEvents
	}
	return out, nil
}

// newWebhookSecret is a signing secret in the Standard Webhooks form.
func newWebhookSecret() (string, error) {
	b := make([]byte, webhookSecretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return webhookSecretPrefix + base64.StdEncoding.EncodeToString(b), nil
}
