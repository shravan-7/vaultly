package mail

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regenerate the golden files with: go test ./internal/mail -run Golden -update
var update = flag.Bool("update", false, "rewrite the golden files")

// Every template renders, in HTML and text, to exactly its reviewed golden
// copy. A change to an email shows up as a diff in review.
func TestRender_Golden(t *testing.T) {
	data := Data{
		Link: "https://app.vaultly.test/verify-email#token=abc123", ExpiresIn: "24 hours",
		// Invitations only; the other templates ignore them.
		InviterName: "Grace <Hopper>", InviterEmail: "grace@example.com", WorkspaceName: "Acme & Co", Role: "admin", PreviousRole: "member",
		// A webhook turned off only.
		WebhookName: "Deploys <prod>",
		// Access requests only.
		VaultName: "Prod <DB>", RequesterEmail: "sam@example.com", Until: "until 9 Dec 2026, 10:00 UTC",
		Reason: "Use <staging> instead",
		// Two-factor codes only.
		Code: "123456",
		// Email changed only.
		NewEmail: "ada.new@example.com",
		// New sign-in only.
		IPAddress: "203.0.113.7",
		// Grant expiry only.
		EndsAt: "9 Dec 2026, 10:00 UTC",
		// Share link opened only.
		SecretLabel: "Prod <DB> password", OpenedAt: "9 Dec 2026, 10:00 UTC", Browser: "Firefox on Linux",
		// Vault exports only.
		ExportFormat: "an encrypted ZIP of every secret", ExportEncrypted: true, Password: "abcde-fghij-kmnpq-rstuv-wxyz2-34567",
	}
	for tmpl := range subjects {
		t.Run(string(tmpl), func(t *testing.T) {
			msg, err := Render(tmpl, "ada@example.com", &data)
			require.NoError(t, err)
			assert.Equal(t, "ada@example.com", msg.To)
			assert.Equal(t, subjects[tmpl], msg.Subject)
			golden(t, string(tmpl)+".html.golden", msg.HTML)
			golden(t, string(tmpl)+".txt.golden", msg.Text)
		})
	}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o600))
	}
	want, err := os.ReadFile(path) //nolint:gosec // a fixed name under testdata/
	require.NoError(t, err, "missing golden file; run with -update")
	assert.Equal(t, string(want), got)
}

// html/template keeps the link an attribute value: a crafted link can't
// break out of href.
func TestRender_EscapesTheLink(t *testing.T) {
	msg, err := Render(TemplateVerifyEmail, "x@example.com", &Data{
		Link: `https://x.test/v#token="><script>alert(1)</script>`, ExpiresIn: "24 hours",
	})
	require.NoError(t, err)
	assert.NotContains(t, msg.HTML, "<script>")
}

// Account emails greet nobody by name: the name is whatever the registrant
// typed, and the address isn't proven theirs yet.
func TestRender_GreetsWithoutAName(t *testing.T) {
	for tmpl := range subjects {
		msg, err := Render(tmpl, "x@example.com", &Data{Link: "https://x.test/v#token=t", ExpiresIn: "24 hours"})
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(msg.Text, "Hi,\n"), msg.Text)
	}
}

func TestRender_UnknownTemplateIsPermanent(t *testing.T) {
	_, err := Render("nope", "x@example.com", &Data{})
	assert.ErrorIs(t, err, ErrPermanent)
}

func TestHumanDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		24 * time.Hour:   "24 hours",
		48 * time.Hour:   "2 days",
		time.Hour:        "1 hour",
		3 * time.Hour:    "3 hours",
		15 * time.Minute: "15 minutes",
	} {
		assert.Equal(t, want, humanDuration(d), d.String())
	}
}

func TestMaskAddress(t *testing.T) {
	assert.Equal(t, "a***@example.com", MaskAddress("alice@example.com"))
	assert.Equal(t, "***", MaskAddress("not-an-address"))
	assert.Equal(t, "***", MaskAddress("@example.com"))
}
