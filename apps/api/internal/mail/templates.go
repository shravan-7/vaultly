package mail

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	texttemplate "text/template"
	"time"
)

// Template names one email. Each has <name>.html.tmpl and <name>.txt.tmpl
// under templates/, both rendered inside the shared layout.
type Template string

// Templates.
const (
	TemplateVerifyEmail Template = "verify_email"
	// Two-factor notices (Slice 4.2).
	TemplateTwoFactorEnabled  Template = "two_factor_enabled"
	TemplateTwoFactorDisabled Template = "two_factor_disabled"
	TemplateTwoFactorCode     Template = "two_factor_code"
	// Passkey notices (Slice 12.2).
	TemplatePasskeyAdded   Template = "passkey_added"
	TemplatePasskeyRemoved Template = "passkey_removed"
	// Sign-in method notices (Slice 4.6).
	TemplateGoogleLinked   Template = "google_linked"
	TemplateGoogleUnlinked Template = "google_unlinked"
	TemplateGitHubLinked   Template = "github_linked"
	TemplateGitHubUnlinked Template = "github_unlinked"
	// Single sign-on (Slice 9.4).
	TemplateOIDCLinked      Template = "oidc_linked"
	TemplateOIDCUnlinked    Template = "oidc_unlinked"
	TemplatePasswordReset   Template = "password_reset"
	TemplatePasswordChanged Template = "password_changed"
	TemplateWorkspaceInvite Template = "workspace_invite"
	// Account self-service (Slice 7.2).
	TemplateEmailChange  Template = "email_change"
	TemplateEmailChanged Template = "email_changed"
	// The current address, when a change is asked for.
	TemplateEmailChangeRequested Template = "email_change_requested"
	TemplateAccountDeleted       Template = "account_deleted"
	// A new browser signed in (Slice 7.3).
	TemplateNewSignIn Template = "new_sign_in"
	// The operator reset two-factor (Slice 7.4).
	TemplateTwoFactorReset Template = "two_factor_reset"
	// Access requests (Slice 3.2, ADR-045).
	TemplateAccessRequested Template = "access_requested"
	TemplateAccessApproved  Template = "access_approved"
	TemplateAccessRejected  Template = "access_rejected"

	// Grant expiry (Slice 3.3).
	TemplateAccessEnding Template = "access_ending"
	TemplateAccessEnded  Template = "access_ended"

	// Someone's role in a workspace changed (Slice 10.1).
	TemplateRoleChanged Template = "role_changed"

	// A webhook that kept failing was turned off (Slice 10.2).
	TemplateWebhookDisabled Template = "webhook_disabled"

	// A share link was opened (Slice 5.1).
	TemplateShareOpened Template = "share_opened"

	// A secret expires within a week (Slice 5.3).
	TemplateSecretExpiring Template = "secret_expiring"
	// A secret's values should have changed by now (ADR-089).
	TemplateSecretRotationDue Template = "secret_rotation_due"
	// TemplateSecretReceived: someone sent a secret you asked for (ADR-092).
	TemplateSecretReceived Template = "secret_received"

	// Vault exports (Slice 6.6): ready (with a link to the app), the ZIP's
	// password (a separate email), and failed.
	TemplateExportReady    Template = "export_ready"
	TemplateExportPassword Template = "export_password"
	TemplateExportFailed   Template = "export_failed"
)

// subjects holds each template's subject line. A template without one is
// unknown.
var subjects = map[Template]string{
	TemplateVerifyEmail:          "Verify your email for Vaultly",
	TemplatePasswordReset:        "Reset your Vaultly password",
	TemplatePasswordChanged:      "Your Vaultly password was changed",
	TemplateEmailChange:          "Confirm your new email for Vaultly",
	TemplateEmailChanged:         "Your Vaultly account's email was changed",
	TemplateEmailChangeRequested: "Someone asked to change your Vaultly email",
	TemplateAccountDeleted:       "Your Vaultly account was deleted",
	TemplateNewSignIn:            "New sign-in to your Vaultly account",
	TemplateTwoFactorReset:       "Two-factor authentication was reset for your Vaultly account",
	TemplateTwoFactorEnabled:     "Two-factor authentication was turned on",
	TemplateTwoFactorDisabled:    "Two-factor authentication was turned off",
	TemplatePasskeyAdded:         "A passkey was added to your Vaultly account",
	TemplatePasskeyRemoved:       "A passkey was removed from your Vaultly account",
	TemplateGoogleLinked:         "Google was linked to your Vaultly account",
	TemplateGoogleUnlinked:       "Google was unlinked from your Vaultly account",
	TemplateGitHubLinked:         "GitHub was linked to your Vaultly account",
	TemplateGitHubUnlinked:       "GitHub was unlinked from your Vaultly account",
	TemplateOIDCLinked:           "Single sign-on was linked to your Vaultly account",
	TemplateOIDCUnlinked:         "Single sign-on was unlinked from your Vaultly account",
	// No code in the subject: it would show on a locked phone screen.
	TemplateTwoFactorCode: "Your Vaultly verification code",
	// Fixed, like every subject: no user-written text goes in a header.
	TemplateWorkspaceInvite: "You're invited to a Vaultly workspace",
	TemplateAccessRequested: "Someone asked for access to a Vaultly vault",
	TemplateAccessApproved:  "Your Vaultly access request was approved",
	TemplateAccessRejected:  "Your Vaultly access request was declined",
	TemplateAccessEnding:    "Your access to a Vaultly vault ends soon",
	TemplateAccessEnded:     "Your access to a Vaultly vault has ended",
	TemplateRoleChanged:     "Your role in a Vaultly workspace changed",
	TemplateWebhookDisabled: "A Vaultly webhook was turned off",
	// Fixed, like every subject: the secret's label stays out of headers.
	TemplateShareOpened: "A Vaultly share link you made was opened",
	// No label in the subject or body: labels are sensitive (ADR-046 §6).
	TemplateSecretExpiring:    "A secret in Vaultly expires soon",
	TemplateSecretReceived:    "The secret you asked for is in Vaultly",
	TemplateSecretRotationDue: "A secret in Vaultly is due to change",
	// Fixed subjects: the vault's name stays out of headers.
	TemplateExportReady:    "Your Vaultly export is ready",
	TemplateExportPassword: "The password for your Vaultly export",
	TemplateExportFailed:   "Your Vaultly export couldn't be prepared",
}

//go:embed templates/*.tmpl
var templateFiles embed.FS

// htmlFuncs are the helpers the HTML templates call: button builds the
// argument of the layout's "button" block.
var htmlFuncs = htmltemplate.FuncMap{
	"button": func(link, label string) map[string]string { return map[string]string{"Link": link, "Label": label} },
}

var (
	htmlTemplates = htmltemplate.Must(htmltemplate.New("").Funcs(htmlFuncs).ParseFS(templateFiles, "templates/*.html.tmpl"))
	textTemplates = texttemplate.Must(texttemplate.New("").ParseFS(templateFiles, "templates/*.txt.tmpl"))
)

// Data is what a template can show. Every field is escaped by html/template
// in the HTML part. Account emails carry no free text from users: they go to
// addresses not yet proven to belong to whoever chose the account's name
// (see service.AccountEmail). Invitations name the workspace and the
// inviter, a verified member, each capped in length (ADR-043).
type Data struct {
	Link      string // the one action the email offers
	ExpiresIn string // human lifetime of the link, e.g. "24 hours"; empty for notices

	// Invitations only.
	InviterName   string `json:"inviterName,omitempty"`
	InviterEmail  string `json:"inviterEmail,omitempty"`
	WorkspaceName string `json:"workspaceName,omitempty"`
	Role          string `json:"role,omitempty"`
	// Role changes: the role Role replaced.
	PreviousRole string `json:"previousRole,omitempty"`
	// A webhook turned off: its name, given by the workspace's admins.
	WebhookName string `json:"webhookName,omitempty"`

	// Access requests: the vault asked for (named by the workspace's
	// admins), who asked (a verified address), until when an approval
	// lasts, and the reason an admin gave for declining. The requester's own
	// message never goes in an email (ADR-040).
	VaultName      string `json:"vaultName,omitempty"`
	RequesterEmail string `json:"requesterEmail,omitempty"`
	Until          string `json:"until,omitempty"`
	Reason         string `json:"reason,omitempty"`

	// Two-factor codes (Slice 4.3): the code itself.
	Code string `json:"code,omitempty"`

	// Email changed (Slice 7.2): the account's new address, told to the
	// old one. A validated address, not free text.
	NewEmail string `json:"newEmail,omitempty"`

	// A new sign-in (Slice 7.3): the client's IP. Browser and OpenedAt
	// (when) are shared with the share-link email.
	IPAddress string `json:"ipAddress,omitempty"`

	// Grant expiry: when access to VaultName ends, or ended.
	EndsAt string `json:"endsAt,omitempty"`

	// Share link opened: the secret's label (named by the workspace),
	// when, and the viewer's browser. Never the secret, the link or its
	// token.
	SecretLabel string `json:"secretLabel,omitempty"`
	OpenedAt    string `json:"openedAt,omitempty"`
	Browser     string `json:"browser,omitempty"`

	// Vault exports (Slice 6.6): what was exported, whether it's encrypted,
	// and (in its own email) the ZIP's password. EndsAt is when it's deleted.
	ExportFormat    string `json:"exportFormat,omitempty"`
	ExportEncrypted bool   `json:"exportEncrypted,omitempty"`
	Password        string `json:"password,omitempty"`
}

// RoleArticle is "an" before "admin", else "a".
func (d *Data) RoleArticle() string {
	if d.Role == "admin" {
		return "an"
	}
	return "a"
}

// Render renders template t for `to`.
func Render(t Template, to string, d *Data) (Message, error) {
	subject, ok := subjects[t]
	if !ok {
		return Message{}, fmt.Errorf("%w: unknown template %q", ErrPermanent, t)
	}
	view := struct {
		*Data
		Subject string
	}{d, subject}

	var html, text bytes.Buffer
	if err := htmlTemplates.ExecuteTemplate(&html, string(t)+".html.tmpl", view); err != nil {
		return Message{}, fmt.Errorf("render %s html: %w", t, err)
	}
	if err := textTemplates.ExecuteTemplate(&text, string(t)+".txt.tmpl", view); err != nil {
		return Message{}, fmt.Errorf("render %s text: %w", t, err)
	}
	return Message{To: to, Subject: subject, HTML: html.String(), Text: text.String()}, nil
}

// humanDuration renders a link lifetime the way the email states it.
func humanDuration(d time.Duration) string {
	switch {
	case d >= 48*time.Hour && d%(24*time.Hour) == 0:
		return fmt.Sprintf("%d days", d/(24*time.Hour))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d hours", (d+30*time.Minute)/time.Hour)
	case d >= time.Hour:
		return "1 hour"
	default:
		return fmt.Sprintf("%d minutes", (d+30*time.Second)/time.Minute)
	}
}
