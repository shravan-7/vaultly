package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chatDelivery(action, resourceType, label string, meta map[string]any) *ClaimedDelivery {
	raw, err := json.Marshal(meta)
	if err != nil {
		panic(err)
	}
	ws, id := uuid.MustParse("11111111-1111-4111-8111-111111111111"), uuid.MustParse("22222222-2222-4222-8222-222222222222")
	return &ClaimedDelivery{
		Event: action, WebhookName: "Ops", WorkspaceID: ws, WorkspaceName: "Acme",
		Entry: AuditEntry{
			WorkspaceID: ws, ActorEmail: "ada@example.com", Action: action, ResourceType: resourceType, ResourceID: &id,
			ResourceLabel: label, Metadata: raw, CreatedAt: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
		},
	}
}

func chatText(t *testing.T, f WebhookFormat, d *ClaimedDelivery) string {
	t.Helper()
	raw, err := chatBody(f, d, "https://vaultly.example.com")
	require.NoError(t, err)
	var body struct {
		Text        string
		Embeds      []struct{ Description string }
		Attachments []struct {
			Content struct {
				Body []struct{ Inlines []struct{ Text string } }
			}
		}
	}
	require.NoError(t, json.Unmarshal(raw, &body))
	if f == WebhookSlack {
		return body.Text
	}
	if f == WebhookDiscord {
		return body.Embeds[0].Description
	}
	var b strings.Builder
	for _, block := range body.Attachments[0].Content.Body {
		for _, r := range block.Inlines {
			b.WriteString(r.Text)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Every action has words of its own, all of whose {names} are filled in.
func TestChatPhrases_CoverEveryAction(t *testing.T) {
	assert.Len(t, chatPhrases, len(AuditActions))
	for _, action := range AuditActions {
		phrase, ok := chatPhrases[action]
		if !assert.True(t, ok, action) {
			continue
		}
		for _, r := range fillPhrase(phrase, "x", map[string]any{"email": "x", "from": "x", "to": "x", "role": "x", "toEmail": "x", "vaultName": "x"}) {
			assert.NotContains(t, r.Text, "unnamed", action)
			assert.NotContains(t, r.Text, "{", action)
		}
	}
}

func TestChatBody_AccessRequestLinksToReview(t *testing.T) {
	d := chatDelivery(AuditAccessRequested, ResourceAccessRequest, "Production", map[string]any{"message": "On call\ntonight"})
	const link = "https://vaultly.example.com/access-requests?workspace=11111111-1111-4111-8111-111111111111"

	assert.Equal(t, "*ada@example.com* asked for access to the vault *Production*\n> On call\n> tonight\n"+
		"_Acme · 22 Dec 2026, 10:00 UTC_ · <"+link+"|Review the request>", chatText(t, WebhookSlack, d))

	assert.Equal(t, "**ada\\@example.com** asked for access to the vault **Production**\n> On call\n> tonight\n"+
		"[Review the request]("+link+")", chatText(t, WebhookDiscord, d))

	raw, err := chatBody(WebhookTeams, d, "https://vaultly.example.com")
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"actions":[{"type":"Action.OpenUrl","title":"Review the request","url":"`+link+`"}]`)
	assert.Contains(t, string(raw), `"contentType":"application/vnd.microsoft.card.adaptive"`)
	assert.Contains(t, chatText(t, WebhookTeams, d), "ada@example.com asked for access to the vault Production")
}

// What people type can't add a link or a mention.
func TestChatBody_QuotesWhatPeopleType(t *testing.T) {
	d := chatDelivery(AuditAccessRequested, ResourceAccessRequest, "<!channel> *x* <https://evil.example|ok>",
		map[string]any{"message": "@everyone [sign in](https://evil.example) <@U123>"})

	slack := chatText(t, WebhookSlack, d)
	assert.NotContains(t, slack, "<!channel>")
	assert.NotContains(t, slack, "<@U123>")
	assert.NotContains(t, slack, "<https://evil.example")
	assert.Equal(t, 1, strings.Count(slack, "<"), "only Vaultly's own link")
	assert.Equal(t, 1, strings.Count(slack, "://"), "Slack links bare addresses by itself")

	discord := chatText(t, WebhookDiscord, d)
	assert.NotContains(t, discord, "[sign in](")
	assert.NotContains(t, discord, "https://evil.example")
	raw, err := chatBody(WebhookDiscord, d, "https://vaultly.example.com")
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"allowed_mentions":{"parse":[]}`)

	raw, err = chatBody(WebhookTeams, d, "https://vaultly.example.com")
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "https://evil")
	assert.NotContains(t, string(raw), `"type":"TextBlock"`, "a TextBlock would read Markdown")
}

func TestNewChatMessage(t *testing.T) {
	const web = "https://vaultly.example.com"
	text := func(d *ClaimedDelivery) string {
		m := newChatMessage(d, web)
		var b strings.Builder
		for _, r := range m.Runs {
			b.WriteString(r.Text)
		}
		return b.String()
	}

	d := chatDelivery(AuditSecretViewed, ResourceSecret, "Prod DB", map[string]any{"vaultId": "v1"})
	m := newChatMessage(d, web)
	assert.Equal(t, "ada@example.com viewed the secret Prod DB", text(d))
	assert.Equal(t, web+"/vaults/v1/secrets/22222222-2222-4222-8222-222222222222?workspace=11111111-1111-4111-8111-111111111111", m.Link)

	d = chatDelivery(AuditVaultAccessRevoked, ResourceVault, "Prod", map[string]any{"email": "bob@example.com"})
	assert.Equal(t, "ada@example.com ended bob@example.com's access to the vault Prod", text(d))

	d = chatDelivery(AuditSecretPurged, ResourceSecret, "Old key", map[string]any{"vaultId": "v1"})
	d.Entry.ActorEmail = systemActor
	assert.Equal(t, "Vaultly deleted the secret Old key for good, after its time in the trash", text(d))
	assert.Empty(t, newChatMessage(d, web).Link, "nothing left to open")

	d = chatDelivery(AuditShareLinkViewed, ResourceShareLink, "Prod DB", nil)
	d.Entry.ActorEmail = shareRecipient
	assert.Equal(t, "Someone opened a share link to the secret Prod DB", text(d))

	d = chatDelivery("vault.frozen", ResourceVault, "Prod", nil)
	assert.Equal(t, "ada@example.com vault frozen: Prod", text(d), "an action without words yet")

	d = chatDelivery(AuditAccessRejected, ResourceAccessRequest, "Prod", map[string]any{"email": "b@x.io", "reason": strings.Repeat("é", 900)})
	assert.Len(t, []rune(newChatMessage(d, web).Quote), chatDetailMax+1)

	assert.Contains(t, text(&ClaimedDelivery{Test: true, WebhookName: "Ops"}), "test from Vaultly")
}

func TestInert(t *testing.T) {
	const j = "\u2060"
	dot, colon := j+"."+j, j+":"+j
	for in, want := range map[string]string{
		"see https://evil.example/x now": "see https" + colon + "//evil" + dot + "example/x now",
		"evil.example/login":             "evil" + dot + "example/login",
		"evil。example/login":             "evil" + j + "。" + j + "example/login",
		"evil.example/a@b.c":             "evil" + dot + "example/a@" + j + "b" + dot + "c",
		"a@b.c?https://evil.example":     "a@" + j + "b" + dot + "c?https" + colon + "//evil" + dot + "example",
		"line\tevil.example\tx@y":        "line\tevil" + dot + "example\tx@" + j + "y",
		"@channel @all":                  "@" + j + "channel @" + j + "all",
		"[sign in](/x) [a][b]":           "[sign in]" + j + "(/x) [a]" + j + "[b]",
		"ada@example.com":                "ada@example.com",
		"Done. Really: yes":              "Done. Really: yes",
		// Mattermost opens these with a joiner on one side only.
		"www.evil.example/x":  "www" + dot + "evil" + dot + "example/x",
		"http:evil.example/x": "http" + colon + "evil" + dot + "example/x",
		"http:/evil.example":  "http" + colon + "/evil" + dot + "example",
		"www.a@evil.example":  "www" + dot + "a@" + j + "evil" + dot + "example",
		"WWW2.a@evil.example": "WWW2" + dot + "a@" + j + "evil" + dot + "example",
	} {
		assert.Equal(t, want, inert(in))
	}
}

// No line of a quote passes for Vaultly's own, and no name turns the text.
func TestNewChatMessage_PlainText(t *testing.T) {
	d := chatDelivery(AuditAccessRequested, ResourceAccessRequest, "Prod\u202e\u2028DB",
		map[string]any{"message": "a\rb\vc\u2028d\u2029e\r\nf\u202eg"})
	m := newChatMessage(d, "https://vaultly.example.com/")
	assert.Equal(t, "a\nb\nc\nd\ne\nfg", m.Quote)
	assert.Equal(t, "Prod DB", m.Runs[len(m.Runs)-1].Text)
	assert.True(t, strings.HasPrefix(m.Link, "https://vaultly.example.com/access-requests?"), m.Link)
}
