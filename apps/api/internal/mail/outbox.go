package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	netmail "net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/hibiken/asynq"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/service"
)

// envelopeAAD binds sealed envelopes to their purpose: a sealed secret or
// any other ciphertext under the master key can't pass for an email.
var envelopeAAD = []byte("vaultly/email/v1")

// errUnknownAccountEmail is an account email kind with no template.
var errUnknownAccountEmail = errors.New("unknown account email kind")

// errUnknownAccessRequestEmail is an access request email kind with no
// template.
var errUnknownAccessRequestEmail = errors.New("unknown access request email kind")

// errUnknownVaultAccessEmail is a grant expiry email kind with no template.
var errUnknownVaultAccessEmail = errors.New("unknown vault access email kind")

// envelope is what an email:send task carries, sealed.
type envelope struct {
	Template Template `json:"t"`
	To       string   `json:"to"`
	Data     Data     `json:"d"`
}

// Enqueuer queues a task. *asynq.Client satisfies it.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// forgotPasswordPath is where a notice's "wasn't you?" link goes.
const forgotPasswordPath = "/forgot-password"

// securityPath is where someone reviews how their account signs in.
const securityPath = "/settings/security"

// accountEmails maps each account email to its template and the web page
// its link opens. Notices (no token) link to a page that acts on nothing by
// itself.
var accountEmails = map[service.AccountEmailKind]struct {
	template Template
	path     string
}{
	service.AccountEmailVerify:          {TemplateVerifyEmail, "/verify-email"},
	service.AccountEmailPasswordReset:   {TemplatePasswordReset, "/reset-password"},
	service.AccountEmailPasswordChanged: {TemplatePasswordChanged, forgotPasswordPath},
	// Account self-service (Slice 7.2). After an email change or a
	// deletion, a reset no longer reaches this address, so the notices
	// point at the app instead.
	service.AccountEmailEmailChange:  {TemplateEmailChange, "/confirm-email"},
	service.AccountEmailEmailChanged: {TemplateEmailChanged, "/signin"},
	// Before the change: resetting the password ends the link (ADR-062).
	service.AccountEmailEmailChangeRequested: {TemplateEmailChangeRequested, forgotPasswordPath},
	service.AccountEmailAccountDeleted:       {TemplateAccountDeleted, "/"},
	// A new browser signed in (Slice 7.3): review the sessions.
	service.AccountEmailNewSignIn: {TemplateNewSignIn, securityPath},
	// The operator reset two-factor (Slice 7.4): sign in and set it up.
	service.AccountEmailTwoFactorReset: {TemplateTwoFactorReset, "/signin"},
	// Two-factor notices (Slice 4.2): if it wasn't you, reset the password.
	service.AccountEmailTwoFactorEnabled:  {TemplateTwoFactorEnabled, forgotPasswordPath},
	service.AccountEmailTwoFactorDisabled: {TemplateTwoFactorDisabled, forgotPasswordPath},
	// Passkeys (Slice 12.2). Resetting the password wouldn't remove one that
	// someone else added: that's done in the settings.
	service.AccountEmailPasskeyAdded:   {TemplatePasskeyAdded, securityPath},
	service.AccountEmailPasskeyRemoved: {TemplatePasskeyRemoved, securityPath},
	// A two-factor code (Slice 4.3); its link is the way out if it wasn't you.
	service.AccountEmailTwoFactorCode: {TemplateTwoFactorCode, forgotPasswordPath},
	// A sign-in provider linked or unlinked (Slices 4.6, 4.7).
	service.AccountEmailGoogleLinked:   {TemplateGoogleLinked, forgotPasswordPath},
	service.AccountEmailGoogleUnlinked: {TemplateGoogleUnlinked, forgotPasswordPath},
	service.AccountEmailGitHubLinked:   {TemplateGitHubLinked, forgotPasswordPath},
	service.AccountEmailGitHubUnlinked: {TemplateGitHubUnlinked, forgotPasswordPath},
	service.AccountEmailOIDCLinked:     {TemplateOIDCLinked, forgotPasswordPath},
	service.AccountEmailOIDCUnlinked:   {TemplateOIDCUnlinked, forgotPasswordPath},
}

// Outbox is the API side of email: it satisfies service.AccountMailer by
// sealing each email and queueing it for the worker.
type Outbox struct {
	queue  Enqueuer
	cipher *crypto.KeyRing
	webURL string
	now    func() time.Time
}

// NewOutbox returns an Outbox that queues on queue, seals with cipher, and
// builds links on webURL (the web app's origin, APP_WEB_URL).
func NewOutbox(queue Enqueuer, cipher *crypto.KeyRing, webURL string) *Outbox {
	return &Outbox{queue: queue, cipher: cipher, webURL: strings.TrimRight(webURL, "/"), now: time.Now}
}

// SendAccountEmail queues e. The token rides in the link's fragment
// (#token=…), which browsers never send to a server, so it stays out of web
// server and proxy logs; the page reads it and posts it to the API.
func (o *Outbox) SendAccountEmail(ctx context.Context, e *service.AccountEmail) error {
	spec, ok := accountEmails[e.Kind]
	if !ok {
		return fmt.Errorf("outbox: %w: %q", errUnknownAccountEmail, e.Kind)
	}
	data := Data{Link: o.webURL + spec.path}
	if e.Token != "" {
		data.Link += "#token=" + url.QueryEscape(e.Token)
		data.ExpiresIn = humanDuration(e.ExpiresAt.Sub(o.now()).Round(time.Minute))
	}
	data.NewEmail = e.NewEmail
	if e.SignIn != nil {
		data.Browser = clip(e.SignIn.Browser, inviteTextMax)
		data.IPAddress = e.SignIn.IPAddress
		data.OpenedAt = e.SignIn.At.UTC().Format("2 Jan 2006, 15:04 UTC")
	}
	if e.Code != "" {
		data.Code = e.Code
		data.ExpiresIn = humanDuration(e.ExpiresAt.Sub(o.now()).Round(time.Minute))
	}
	return o.enqueue(ctx, &envelope{Template: spec.template, To: e.To, Data: data})
}

// inviteTextMax caps the user-written names an invitation shows.
const inviteTextMax = 64

// SendInviteEmail queues a workspace invitation (Slice 2.5). Like account
// emails, the token rides in the link's fragment: /invite#token=….
func (o *Outbox) SendInviteEmail(ctx context.Context, e *service.InviteEmail) error {
	inviter := e.InviterName
	if strings.TrimSpace(inviter) == "" {
		inviter = e.InviterEmail
	}
	return o.enqueue(ctx, &envelope{
		Template: TemplateWorkspaceInvite,
		To:       e.To,
		Data: Data{
			Link:          o.webURL + "/invite#token=" + url.QueryEscape(e.Token),
			ExpiresIn:     humanDuration(e.ExpiresAt.Sub(o.now()).Round(time.Minute)),
			InviterName:   clip(inviter, inviteTextMax),
			InviterEmail:  e.InviterEmail,
			WorkspaceName: clip(e.WorkspaceName, inviteTextMax),
			Role:          string(e.Role),
		},
	})
}

// accessRequestTemplates maps each access request email to its template.
var accessRequestTemplates = map[service.AccessRequestEmailKind]Template{
	service.AccessRequestEmailNew:      TemplateAccessRequested,
	service.AccessRequestEmailApproved: TemplateAccessApproved,
	service.AccessRequestEmailRejected: TemplateAccessRejected,
}

// accessReasonMax caps the decline reason an email repeats.
const accessReasonMax = 500

// SendAccessRequestEmail queues an access request email (Slice 3.2): to an
// admin about a new request (linking to the queue), or to the requester
// about the decision (linking to the vault, or their requests).
func (o *Outbox) SendAccessRequestEmail(ctx context.Context, e *service.AccessRequestEmail) error {
	t, ok := accessRequestTemplates[e.Kind]
	if !ok {
		return fmt.Errorf("outbox: %w %q", errUnknownAccessRequestEmail, e.Kind)
	}
	data := Data{
		Link:           o.webURL + "/access-requests",
		VaultName:      clip(e.VaultName, inviteTextMax),
		WorkspaceName:  clip(e.WorkspaceName, inviteTextMax),
		RequesterEmail: e.RequesterEmail,
		Reason:         clip(e.Reason, accessReasonMax),
	}
	if e.Kind == service.AccessRequestEmailApproved {
		data.Link = o.webURL + "/vaults/" + url.PathEscape(e.VaultID.String())
		data.Until = "permanently"
		if e.ExpiresAt != nil {
			data.Until = "until " + e.ExpiresAt.UTC().Format("2 Jan 2006, 15:04 UTC")
		}
	}
	return o.enqueue(ctx, &envelope{Template: t, To: e.To, Data: data})
}

// vaultAccessTemplates maps each grant expiry email to its template.
var vaultAccessTemplates = map[service.VaultAccessEmailKind]Template{
	service.VaultAccessEmailEnding: TemplateAccessEnding,
	service.VaultAccessEmailEnded:  TemplateAccessEnded,
}

// SendVaultAccessEmail queues a grant expiry email (Slice 3.3): access ends
// within the hour, or has ended. Both link to the vault: while access lasts
// it opens, and afterwards its locked page offers to request access again.
func (o *Outbox) SendVaultAccessEmail(ctx context.Context, e *service.VaultAccessEmail) error {
	t, ok := vaultAccessTemplates[e.Kind]
	if !ok {
		return fmt.Errorf("outbox: %w %q", errUnknownVaultAccessEmail, e.Kind)
	}
	return o.enqueue(ctx, &envelope{Template: t, To: e.To, Data: Data{
		Link:          o.webURL + "/vaults/" + url.PathEscape(e.VaultID.String()),
		VaultName:     clip(e.VaultName, inviteTextMax),
		WorkspaceName: clip(e.WorkspaceName, inviteTextMax),
		EndsAt:        e.ExpiresAt.UTC().Format("2 Jan 2006, 15:04 UTC"),
	}})
}

// SendRoleChangeEmail queues the "your role changed" email (Slice 10.1). It
// links to the app, and names the workspace and both roles.
func (o *Outbox) SendRoleChangeEmail(ctx context.Context, e *service.RoleChangeEmail) error {
	return o.enqueue(ctx, &envelope{Template: TemplateRoleChanged, To: e.To, Data: Data{
		Link:          o.webURL + "/dashboard",
		WorkspaceName: clip(e.WorkspaceName, inviteTextMax),
		PreviousRole:  string(e.From),
		Role:          string(e.Role),
	}})
}

// SendWebhookDisabledEmail queues "a webhook was turned off" (Slice 10.2). It
// links to the webhook in the app; its URL is never in the email.
func (o *Outbox) SendWebhookDisabledEmail(ctx context.Context, e *service.WebhookDisabledEmail) error {
	return o.enqueue(ctx, &envelope{Template: TemplateWebhookDisabled, To: e.To, Data: Data{
		Link:          o.webURL + "/settings/webhooks/" + e.WebhookID.String(),
		WorkspaceName: clip(e.WorkspaceName, inviteTextMax),
		WebhookName:   clip(e.WebhookName, inviteTextMax),
	}})
}

// SendShareOpenedEmail queues the "your share link was opened" email
// (Slice 5.1). It links to the share links page, where the creator sees the
// view; it never contains the secret, the link's URL or its token.
func (o *Outbox) SendShareOpenedEmail(ctx context.Context, e *service.ShareOpenedEmail) error {
	return o.enqueue(ctx, &envelope{Template: TemplateShareOpened, To: e.To, Data: Data{
		Link:        o.webURL + "/share-links",
		SecretLabel: clip(e.SecretLabel, inviteTextMax),
		OpenedAt:    e.OpenedAt.UTC().Format("2 Jan 2006, 15:04 UTC"),
		Browser:     clip(e.Browser, inviteTextMax),
	}})
}

// SendExportReadyEmail queues "your export is ready" (Slice 6.6). It links
// to the export's page in the app, where a signed-in requester gets a
// download link; the email never carries the file's link or its password.
func (o *Outbox) SendExportReadyEmail(ctx context.Context, e *service.ExportReadyEmail) error {
	format := "a .env file of its API keys and environment files"
	if e.Format == service.ExportFormatZip {
		format = "an encrypted ZIP of every secret"
	}
	return o.enqueue(ctx, &envelope{Template: TemplateExportReady, To: e.To, Data: Data{
		Link:            e.Link,
		VaultName:       clip(e.VaultName, inviteTextMax),
		WorkspaceName:   clip(e.WorkspaceName, inviteTextMax),
		EndsAt:          e.ExpiresAt.UTC().Format("2 Jan 2006, 15:04 UTC"),
		ExportFormat:    format,
		ExportEncrypted: e.Format == service.ExportFormatZip,
	}})
}

// SendExportPasswordEmail queues a ZIP export's password, apart from the
// ready email (Slice 6.6). Sealed like every envelope (ADR-040).
func (o *Outbox) SendExportPasswordEmail(ctx context.Context, e *service.ExportPasswordEmail) error {
	return o.enqueue(ctx, &envelope{Template: TemplateExportPassword, To: e.To, Data: Data{
		VaultName: clip(e.VaultName, inviteTextMax),
		Password:  e.Password,
	}})
}

// SendExportFailedEmail queues "your export couldn't be prepared".
func (o *Outbox) SendExportFailedEmail(ctx context.Context, e *service.ExportFailedEmail) error {
	return o.enqueue(ctx, &envelope{Template: TemplateExportFailed, To: e.To, Data: Data{
		Link:      o.webURL + "/vaults",
		VaultName: clip(e.VaultName, inviteTextMax),
	}})
}

// SendSecretExpiryEmail queues the "a secret expires soon" email (Slice 5.3).
// It names the vault and workspace and the date, and links to the secret; it
// never carries the secret's label (ADR-046 §6).
func (o *Outbox) SendSecretExpiryEmail(ctx context.Context, e *service.SecretExpiryEmail) error {
	return o.sendSecretEmail(ctx, TemplateSecretExpiring, e)
}

// SendSecretRotationEmail queues the "a secret is due to change" email
// (ADR-089), with the same care.
func (o *Outbox) SendSecretRotationEmail(ctx context.Context, e *service.SecretExpiryEmail) error {
	return o.sendSecretEmail(ctx, TemplateSecretRotationDue, e)
}

// SendSecretReceivedEmail queues the "your secret came" email (ADR-092).
func (o *Outbox) SendSecretReceivedEmail(ctx context.Context, e *service.SecretReceivedEmail) error {
	return o.enqueue(ctx, &envelope{Template: TemplateSecretReceived, To: e.To, Data: Data{
		Link:          o.webURL + "/vaults/" + url.PathEscape(e.VaultID.String()) + "/secrets/" + url.PathEscape(e.SecretID.String()),
		VaultName:     clip(e.VaultName, inviteTextMax),
		WorkspaceName: clip(e.WorkspaceName, inviteTextMax),
	}})
}

func (o *Outbox) sendSecretEmail(ctx context.Context, t Template, e *service.SecretExpiryEmail) error {
	return o.enqueue(ctx, &envelope{Template: t, To: e.To, Data: Data{
		Link:          o.webURL + "/vaults/" + url.PathEscape(e.VaultID.String()) + "/secrets/" + url.PathEscape(e.SecretID.String()),
		VaultName:     clip(e.VaultName, inviteTextMax),
		WorkspaceName: clip(e.WorkspaceName, inviteTextMax),
		EndsAt:        e.ExpiresAt.UTC().Format("2 Jan 2006, 15:04 UTC"),
	}})
}

// clip shortens s to at most n runes, marking the cut, and flattens line
// breaks so a name can't lay out a paragraph of its own.
func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (o *Outbox) enqueue(ctx context.Context, env *envelope) error {
	if service.IsServiceAccountEmail(env.To) {
		// A service account has no inbox (Slice 8.1): its address is
		// under .invalid. Grants to it, and their expiry, send nothing.
		return nil
	}
	plain, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("outbox: encode: %w", err)
	}
	sealed, err := o.cipher.Seal(plain, envelopeAAD)
	if err != nil {
		return fmt.Errorf("outbox: seal: %w", err)
	}
	if _, err := o.queue.EnqueueContext(ctx, jobs.NewSendEmailTask([]byte(sealed))); err != nil {
		return fmt.Errorf("outbox: enqueue: %w", err)
	}
	return nil
}

// openEnvelope reverses Outbox.enqueue.
func openEnvelope(cipher *crypto.KeyRing, sealed []byte) (envelope, error) {
	plain, err := cipher.Open(string(sealed), envelopeAAD)
	if err != nil {
		return envelope{}, fmt.Errorf("open envelope: %w", err)
	}
	var env envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		return envelope{}, fmt.Errorf("decode envelope: %w", err)
	}
	return env, nil
}

// FormatFrom builds the From address from EMAIL_FROM_NAME and
// EMAIL_FROM_ADDRESS.
func FormatFrom(name, address string) *netmail.Address {
	return &netmail.Address{Name: name, Address: address}
}
