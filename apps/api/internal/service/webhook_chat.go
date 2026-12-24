package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Chat formats (Slice 10.3, ADR-075): the same deliveries, written as a
// message a person reads. Names, labels and messages in them come from
// users, so each format quotes them its own way: none may add a link or a
// mention.

// WebhookFormat is how a delivery's body is written.
type WebhookFormat string

// The formats. WebhookJSON is the signed payload; the others are what those
// services' incoming webhooks accept, and aren't signed (their URL is the
// credential).
const (
	WebhookJSON    WebhookFormat = "json"
	WebhookSlack   WebhookFormat = "slack"
	WebhookDiscord WebhookFormat = "discord"
	WebhookTeams   WebhookFormat = "teams"
)

func (f WebhookFormat) valid() bool {
	switch f {
	case WebhookJSON, WebhookSlack, WebhookDiscord, WebhookTeams:
		return true
	}
	return false
}

// chatDetailMax bounds what's quoted from a person's own text.
const chatDetailMax = 500

// chatPhrases say what each action did, after who did it. {label} is what
// it was done to; other names in braces are the entry's metadata.
var chatPhrases = map[string]string{
	AuditSecretCreated:          "created the secret {label}",
	AuditSecretUpdated:          "changed the secret {label}",
	AuditSecretViewed:           "viewed the secret {label}",
	AuditSecretDeleted:          "moved the secret {label} to the trash",
	AuditSecretRestored:         "restored the secret {label} from the trash",
	AuditSecretExpired:          "marked the secret {label} as expired",
	AuditSecretPurged:           "deleted the secret {label} for good, after its time in the trash",
	AuditSecretExpiryWarned:     "warned that the secret {label} is about to expire",
	AuditSecretExpiryExtended:   "gave the secret {label} a later expiry",
	AuditSecretHealthChecked:    "checked the health of the secrets they can open",
	AuditSecretRotationDue:      "reminded people that the secret {label} is due to change",
	AuditSecretMoved:            "moved the secret {label} to another vault",
	AuditSecretCopied:           "copied the secret {label}",
	AuditSecretMarkedChanged:    "marked the secret {label} as changed after someone left",
	AuditSecretVersionViewed:    "viewed an old version of the secret {label}",
	AuditSecretVersionsCompared: "compared versions of the secret {label}",
	AuditSecretVersionRestored:  "restored an old version of the secret {label}",
	AuditSecretVersionLabeled:   "labeled a version of the secret {label}",

	AuditVaultCreated:        "created the vault {label}",
	AuditVaultUpdated:        "changed the vault {label}",
	AuditVaultDeleted:        "deleted the vault {label}",
	AuditVaultRestored:       "restored the vault {label}",
	AuditVaultPurged:         "deleted the vault {label} for good",
	AuditVaultExported:       "exported the vault {label}",
	AuditVaultExportBuilt:    "built an export of the vault {label}",
	AuditVaultImported:       "imported secrets into the vault {label}",
	AuditVaultAccessGranted:  "gave {email} access to the vault {label}",
	AuditVaultAccessChanged:  "changed how long {email} can open the vault {label}",
	AuditVaultAccessRevoked:  "ended {email}'s access to the vault {label}",
	AuditVaultAccessExpired:  "ended {email}'s access to the vault {label}: its time ran out",
	AuditVaultAccessExported: "exported who can open the vaults",

	AuditGroupCreated:       "created the group {label}",
	AuditGroupRenamed:       "renamed the group {from} to {to}",
	AuditGroupDeleted:       "deleted the group {label} and the access it gave",
	AuditGroupMemberAdded:   "added {email} to the group {label}",
	AuditGroupMemberRemoved: "took {email} out of the group {label}",
	AuditGroupVaultAdded:    "opened the vault {vaultName} to the group {label}",
	AuditGroupVaultRemoved:  "closed the vault {vaultName} to the group {label}",

	AuditWorkspaceCreated:            "created the workspace {label}",
	AuditWorkspaceRenamed:            "renamed the workspace from {from} to {to}",
	AuditWorkspaceDeleted:            "deleted the workspace {label}",
	AuditWorkspaceRestored:           "restored the workspace {label}",
	AuditWorkspaceIPAllowlistChanged: "changed where the workspace may be used from",
	AuditOwnershipTransferred:        "made {toEmail} the owner of the workspace",

	AuditSecretRequestCreated:   "made a link to ask for the secret {label}",
	AuditSecretRequestAnswered:  "sent the secret {label} that was asked for",
	AuditSecretRequestWithdrawn: "withdrew the request for the secret {label}",

	AuditShareLinkCreated:      "shared the secret {label} with a link",
	AuditShareLinkViewed:       "opened a share link to the secret {label}",
	AuditShareLinkRevoked:      "revoked a share link to the secret {label}",
	AuditShareLinkUnlocked:     "unlocked a share link to the secret {label} with its password",
	AuditShareLinkUnlockFailed: "entered a wrong password for a share link to the secret {label}",

	AuditMemberInvited:        "invited {label} as {role}",
	AuditMemberInviteResent:   "sent {label} their invitation again",
	AuditMemberInviteCanceled: "canceled {label}'s invitation",
	AuditMemberJoined:         "joined as {role}",
	AuditMemberRoleChanged:    "changed {label}'s role from {from} to {to}",
	AuditMemberRemoved:        "removed {label} from the workspace",
	AuditMemberLeft:           "left the workspace",

	AuditAccessRequested: "asked for access to the vault {label}",
	AuditAccessApproved:  "approved {email}'s request for the vault {label}",
	AuditAccessRejected:  "rejected {email}'s request for the vault {label}",
	AuditAccessWithdrawn: "withdrew their request for the vault {label}",

	AuditUserPasswordChanged: "changed their password",
	AuditUserNameChanged:     "changed their name to {to}",
	AuditUserEmailChanged:    "changed their email address from {from} to {to}",
	AuditUserDeleted:         "deleted their account",
	AuditUserTwoFactorReset:  "reset two-factor sign-in for {label}",

	AuditServiceAccountCreated:      "created the service account {label}",
	AuditServiceAccountRenamed:      "renamed the service account {from} to {to}",
	AuditServiceAccountRoleChanged:  "changed the service account {label} from {from} to {to}",
	AuditServiceAccountDeleted:      "deleted the service account {label}",
	AuditServiceAccountTokenCreated: "created a token for the service account {label}",
	AuditServiceAccountTokenRevoked: "revoked a token of the service account {label}",

	AuditWebhookCreated:       "created the webhook {label}",
	AuditWebhookUpdated:       "changed the webhook {label}",
	AuditWebhookDeleted:       "deleted the webhook {label}",
	AuditWebhookSecretRotated: "replaced the signing secret of the webhook {label}",
	AuditWebhookDisabled:      "turned off the webhook {label}, which kept failing",
}

// chatRun is a stretch of a message: Vaultly's words, or a Name to show in
// bold.
type chatRun struct {
	Text string
	Name bool
}

// chatMessage is an event as a sentence, before a format writes it.
type chatMessage struct {
	Runs []chatRun
	// Quote is what the person wrote: why they ask, or why they said no.
	Quote string
	// Link opens it in Vaultly; "" when there's nothing to open.
	Link, LinkText string
	Workspace      string
	At             time.Time
}

// newChatMessage describes a delivery for people.
func newChatMessage(d *ClaimedDelivery, webURL string) chatMessage {
	m := chatMessage{Workspace: oneLine(d.WorkspaceName), At: d.CreatedAt}
	if d.Test {
		m.Runs = []chatRun{{Text: "This is a test from Vaultly. Events for "}, {Text: oneLine(d.WebhookName), Name: true}, {Text: " will show here."}}
		return m
	}
	e := &d.Entry
	m.At = e.CreatedAt
	var meta map[string]any
	if len(e.Metadata) > 0 && json.Unmarshal(e.Metadata, &meta) != nil {
		meta = nil
	}
	m.Runs = append(m.Runs, chatRun{Text: chatActor(e), Name: true}, chatRun{Text: " "})
	phrase, ok := chatPhrases[e.Action]
	if !ok {
		phrase = strings.NewReplacer(".", " ", "_", " ").Replace(e.Action) + ": {label}"
	}
	m.Runs = append(m.Runs, fillPhrase(phrase, e.ResourceLabel, meta)...)
	switch e.Action {
	case AuditAccessRequested:
		m.Quote = metaString(meta, metaMessage)
	case AuditAccessRejected:
		m.Quote = metaString(meta, metaReason)
	}
	m.Quote = truncateRunes(strings.TrimSpace(lineBreaks.Replace(visible(m.Quote))), chatDetailMax)
	if path := chatPath(e, meta); path != "" {
		// The link says which workspace: theirs may be on another.
		m.Link = strings.TrimRight(webURL, "/") + path + "?workspace=" + e.WorkspaceID.String()
		m.LinkText = "Open in Vaultly"
		if e.Action == AuditAccessRequested {
			m.LinkText = "Review the request"
		}
	}
	return m
}

func chatActor(e *AuditEntry) string {
	switch e.ActorEmail {
	case shareRecipient:
		return "Someone"
	case "", systemActor:
		return "Vaultly"
	}
	return e.ActorEmail
}

func metaString(meta map[string]any, key string) string {
	s, ok := meta[key].(string)
	if !ok {
		return ""
	}
	return s
}

// fillPhrase splits a phrase at its {names} and fills them in.
func fillPhrase(phrase, label string, meta map[string]any) []chatRun {
	var out []chatRun
	for phrase != "" {
		before, rest, found := strings.Cut(phrase, "{")
		if before != "" {
			out = append(out, chatRun{Text: before})
		}
		if !found {
			break
		}
		key, after, _ := strings.Cut(rest, "}")
		value := label
		if key != "label" {
			value = metaString(meta, key)
		}
		if value = oneLine(value); value == "" {
			value = "(unnamed)"
		}
		out = append(out, chatRun{Text: value, Name: true})
		phrase = after
	}
	return out
}

// chatPath is the page an event is about, "" without one.
func chatPath(e *AuditEntry, meta map[string]any) string {
	if e.ResourceID == nil {
		return ""
	}
	switch e.Action {
	case AuditVaultDeleted, AuditVaultPurged, AuditSecretDeleted, AuditSecretPurged, AuditServiceAccountDeleted, AuditWebhookDeleted, AuditWorkspaceDeleted, AuditGroupDeleted:
		return ""
	}
	id := e.ResourceID.String()
	switch e.ResourceType {
	case ResourceAccessRequest:
		return "/access-requests"
	case ResourceVault:
		return "/vaults/" + id
	case ResourceSecret:
		return secretPath(metaString(meta, metaVaultID), id)
	case ResourceSecretRequest:
		return "/vaults/" + metaString(meta, metaVaultID)
	case ResourceShareLink:
		return secretPath(metaString(meta, metaVaultID), metaString(meta, "secretId"))
	case ResourceMember, ResourceInvite:
		return "/settings/members"
	case ResourceGroup:
		return "/settings/groups/" + id
	case ResourceServiceAccount:
		return "/settings/service-accounts/" + id
	case ResourceWebhook:
		return "/settings/webhooks/" + id
	}
	return ""
}

func secretPath(vaultID, secretID string) string {
	if vaultID == "" || secretID == "" {
		return ""
	}
	return "/vaults/" + url.PathEscape(vaultID) + "/secrets/" + url.PathEscape(secretID)
}

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + "…"
}

// chatBody writes a delivery in a chat format.
func chatBody(f WebhookFormat, d *ClaimedDelivery, webURL string) ([]byte, error) {
	m := newChatMessage(d, webURL)
	switch f {
	case WebhookSlack:
		return json.Marshal(newSlackBody(&m))
	case WebhookDiscord:
		return json.Marshal(newDiscordBody(&m))
	case WebhookTeams:
		return json.Marshal(newTeamsBody(&m))
	case WebhookJSON: // not a chat format
	}
	return nil, fmt.Errorf("%w: %q", ErrWebhookFormat, f)
}

// lineBreaks turns every character a client may break a line at into \n, so
// each line of a quote is marked as one.
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// visible drops the characters that change the direction of the text after
// them, which could make a message read as something else.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}

func oneLine(s string) string { return strings.Join(strings.Fields(visible(s)), " ") }

var (
	word = regexp.MustCompile(`\S+`)
	// wholeMail can open only a mail program, except that www.a@evil.example
	// is a web address to some clients.
	wholeMail = regexp.MustCompile(`^[\w.%+-]+@[\w-]+(\.[\w-]+)+$`)
	wwwStart  = regexp.MustCompile(`(?i)^www\d*\.`)
)

// joiner is an invisible character no web address or @name goes across.
const joiner = "\u2060"

// inert breaks links and mentions in what people typed with invisible word
// joiners, so a client shows only text: Slack links bare addresses by
// itself, and Mattermost and Rocket.Chat read Markdown and @names. An email
// address stays whole.
func inert(s string) string {
	return word.ReplaceAllStringFunc(s, func(w string) string {
		if wholeMail.MatchString(w) && !wwwStart.MatchString(w) {
			return w
		}
		return inertWord([]rune(w))
	})
}

// inertWord puts joiners where a client would see a link or a mention: at a
// dot inside a name, after a scheme, in a Markdown link and at an @name.
// They go on both sides of a dot or colon, as Mattermost matches a link up
// to a joiner and then drops the joiner from the address.
func inertWord(w []rune) string {
	var b strings.Builder
	for i, r := range w {
		var next rune
		if i+1 < len(w) {
			next = w[i+1]
		}
		switch {
		case r == '@':
			b.WriteString("@" + joiner)
		case next == 0:
			b.WriteRune(r)
		case r == ':', strings.ContainsRune(".。．｡", r) && (unicode.IsLetter(next) || unicode.IsNumber(next)):
			b.WriteString(joiner + string(r) + joiner)
		case r == ']' && (next == '(' || next == '['):
			b.WriteString("]" + joiner)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// slackEscaper: Slack's own links and mentions are written <…>, so escaping
// its three control characters keeps those out; inert sees to the rest.
var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// slackBody uses only text, not blocks: Mattermost and Rocket.Chat accept
// Slack's format too, but show only that.
type slackBody struct {
	Text        string `json:"text"`
	UnfurlLinks bool   `json:"unfurl_links"` //nolint:tagliatelle // Slack's name
	UnfurlMedia bool   `json:"unfurl_media"` //nolint:tagliatelle // Slack's name
}

func newSlackBody(m *chatMessage) slackBody {
	var b strings.Builder
	for _, r := range m.Runs {
		text := slackEscaper.Replace(r.Text)
		if r.Name {
			text = inert(text)
			// An asterisk inside would end the bold.
			text = "*" + strings.ReplaceAll(text, "*", "∗") + "*"
		}
		b.WriteString(text)
	}
	for _, line := range quoteLines(m.Quote) {
		b.WriteString("\n> " + inert(slackEscaper.Replace(line)))
	}
	b.WriteString("\n_" + inert(slackEscaper.Replace(strings.ReplaceAll(m.Workspace, "_", "＿"))) + " · " + chatTime(m.At) + "_")
	if m.Link != "" {
		b.WriteString(" · <" + m.Link + "|" + m.LinkText + ">")
	}
	return slackBody{Text: b.String()}
}

func quoteLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func chatTime(t time.Time) string { return t.UTC().Format("2 Jan 2006, 15:04 UTC") }

// discordEscape backslashes everything Discord's Markdown could read, and
// the colon that would make a bare address a link.
func discordEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\*_~`|<>[]()#-:@", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

type discordBody struct {
	Embeds []discordEmbed `json:"embeds"`
	// AllowedMentions names nobody, so nobody is pinged whatever a label says.
	AllowedMentions discordMentions `json:"allowed_mentions"` //nolint:tagliatelle // Discord's name
}

type discordEmbed struct {
	Description string        `json:"description"`
	Footer      discordFooter `json:"footer"`
	Timestamp   string        `json:"timestamp"`
}

type discordFooter struct {
	Text string `json:"text"`
}

type discordMentions struct {
	Parse []string `json:"parse"`
}

func newDiscordBody(m *chatMessage) discordBody {
	var b strings.Builder
	for _, r := range m.Runs {
		text := discordEscape(r.Text)
		if r.Name {
			text = "**" + text + "**"
		}
		b.WriteString(text)
	}
	for _, line := range quoteLines(m.Quote) {
		b.WriteString("\n> " + discordEscape(line))
	}
	if m.Link != "" {
		b.WriteString("\n[" + m.LinkText + "](" + m.Link + ")")
	}
	return discordBody{
		Embeds: []discordEmbed{{
			Description: b.String(), Footer: discordFooter{Text: m.Workspace}, Timestamp: m.At.UTC().Format(time.RFC3339),
		}},
		AllowedMentions: discordMentions{Parse: []string{}},
	}
}

// teamsBody holds an Adaptive Card, which is what Teams' workflow webhooks
// take. Its text is TextRuns, which Teams shows as they are: a TextBlock
// would read Markdown.
type teamsBody struct {
	Type        string            `json:"type"`
	Attachments []teamsAttachment `json:"attachments"`
}

// teamsMessage is the type of a post to a channel.
const teamsMessage = "message"

type teamsAttachment struct {
	ContentType string    `json:"contentType"`
	ContentURL  *string   `json:"contentUrl"` // required, and null for a card
	Content     teamsCard `json:"content"`
}

type teamsCard struct {
	Schema  string        `json:"$schema"`
	Type    string        `json:"type"`
	Version string        `json:"version"`
	Body    []teamsBlock  `json:"body"`
	Actions []teamsAction `json:"actions,omitempty"`
}

type teamsBlock struct {
	Type    string     `json:"type"`
	Inlines []teamsRun `json:"inlines"`
}

type teamsRun struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	Weight string `json:"weight,omitempty"`
	Size   string `json:"size,omitempty"`
	Italic bool   `json:"italic,omitempty"`
	Subtle bool   `json:"isSubtle,omitempty"`
}

type teamsAction struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

func newTeamsBody(m *chatMessage) teamsBody {
	block := func(runs ...teamsRun) teamsBlock {
		for i := range runs {
			runs[i].Type = "TextRun"
		}
		return teamsBlock{Type: "RichTextBlock", Inlines: runs}
	}
	sentence := make([]teamsRun, len(m.Runs))
	for i, r := range m.Runs {
		sentence[i].Text = r.Text
		if r.Name {
			sentence[i].Text = inert(r.Text)
			sentence[i].Weight = "Bolder"
		}
	}
	card := teamsCard{
		Schema: "http://adaptivecards.io/schemas/adaptive-card.json", Type: "AdaptiveCard", Version: "1.4",
		Body: []teamsBlock{block(sentence...)},
	}
	if m.Quote != "" {
		card.Body = append(card.Body, block(teamsRun{Text: inert(m.Quote), Italic: true}))
	}
	card.Body = append(card.Body, block(teamsRun{Text: inert(m.Workspace) + " · " + chatTime(m.At), Size: "Small", Subtle: true}))
	if m.Link != "" {
		card.Actions = []teamsAction{{Type: "Action.OpenUrl", Title: m.LinkText, URL: m.Link}}
	}
	return teamsBody{
		Type:        teamsMessage,
		Attachments: []teamsAttachment{{ContentType: "application/vnd.microsoft.card.adaptive", Content: card}},
	}
}
