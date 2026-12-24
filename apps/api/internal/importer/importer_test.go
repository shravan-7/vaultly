package importer_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/importer"
	"github.com/shravan-7/vaultly/internal/service"
)

func sample(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name) //nolint:gosec // the test's own fixtures
	require.NoError(t, err)
	return string(b)
}

func byLabel(res importer.Result) map[string]service.SecretInput {
	out := map[string]service.SecretInput{}
	for i := range res.Rows {
		out[res.Rows[i].Input.Label] = res.Rows[i].Input
	}
	return out
}

func TestEnv_AsVariables(t *testing.T) {
	res, err := importer.Parse(importer.FormatEnv, sample(t, "sample-env.txt"), &importer.Options{EnvMode: importer.EnvAsVariables})
	require.NoError(t, err)
	got := byLabel(res)
	assert.Len(t, got, 4)
	assert.Equal(t, service.SecretTypeAPIKey, got["DATABASE_URL"].Type)
	assert.Equal(t, "postgres://app:pw@db.internal/checkout", got["DATABASE_URL"].Fields["key"])
	assert.Equal(t, "sk_live_abc\n", got["STRIPE_KEY"].Fields["key"], "export prefix, double-quote escapes")
	assert.Equal(t, "-----BEGIN KEY-----\nabc\n-----END KEY-----", got["TLS_KEY"].Fields["key"], "single quotes span lines")
	assert.Equal(t, "debug", got["LOG_LEVEL"].Fields["key"], "trailing comment dropped")

	require.Len(t, res.Problems, 2)
	assert.Equal(t, service.ImportProblem{Row: 4, Label: "EMPTY", Reason: "the value is empty"}, res.Problems[1])
	assert.Equal(t, 8, res.Problems[0].Row)
	assert.Equal(t, "isn't NAME=value", res.Problems[0].Reason)
	// Line numbers follow the file: TLS_KEY's value took three.
	assert.Equal(t, 9, res.Rows[3].Row)
}

func TestEnv_AsFile(t *testing.T) {
	content := "A=1\nB='two words'\n"
	res, err := importer.Parse(importer.FormatEnv, content, &importer.Options{Label: "  Checkout\nenv "})
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)
	in := res.Rows[0].Input
	assert.Equal(t, service.SecretTypeEnvFile, in.Type)
	assert.Equal(t, "Checkout env", in.Label)
	assert.Equal(t, content, in.Fields["content"], "kept as written")

	// A bad line would break `vaultly env` later: the file isn't taken.
	res, err = importer.Parse(importer.FormatEnv, sample(t, "sample-env.txt"), nil)
	require.NoError(t, err)
	assert.Empty(t, res.Rows)
	require.Len(t, res.Problems, 1)
	assert.Equal(t, "Imported .env", res.Problems[0].Label)
}

func TestBitwarden(t *testing.T) {
	res, err := importer.Parse(importer.FormatBitwarden, sample(t, "bitwarden.json"), nil)
	require.NoError(t, err)
	got := byLabel(res)
	require.Len(t, got, 4)

	login := got["Admin console"]
	assert.Equal(t, service.SecretTypePassword, login.Type)
	assert.Equal(t, service.SecretFields{
		"username": "admin", "password": "hunter2", "url": "https://admin.test", "notes": "rotate monthly",
		"oneTimeKey": "otpauth://totp/x?secret=JBSWY3DPEHPK3PXP",
	}, login.Fields)
	assert.Equal(t, []string{"work-servers"}, login.Tags, "the folder")
	assert.Equal(t, []service.CustomField{
		{Name: "URL 2", Value: "https://backup.test"},
		{Name: "PIN", Value: "1234", Hidden: true},
		{Name: "Region", Value: "eu"},
		{Name: "password 2", Value: "clash"}, // renamed, not refused; linked left out
	}, login.CustomFields)

	assert.Equal(t, service.SecretFields{"content": "12-34-56"}, got["Office safe"].Fields)
	assert.Equal(t, service.SecretTypeSecureNote, got["Office safe"].Type)

	key := got["Bastion"]
	assert.Equal(t, service.SecretTypeSSHKey, key.Type)
	assert.Equal(t, "ssh-ed25519 AAAA", key.Fields["publicKey"])
	assert.Equal(t, []service.CustomField{
		{Name: "Fingerprint", Value: "SHA256:abc"}, {Name: "Notes", Value: "ubuntu@10.0.0.1"},
	}, key.CustomFields)

	// The service decides "No password"; a card the importer refuses.
	assert.Contains(t, got, "No password")
	require.Len(t, res.Problems, 1)
	assert.Equal(t, service.ImportProblem{Row: 3, Label: "Company card", Reason: "Bitwarden cards have no matching type here"}, res.Problems[0])
}

func TestBitwarden_RefusesWhatItCantRead(t *testing.T) {
	for name, content := range map[string]string{
		"encrypted":      `{"encrypted": true, "items": []}`,
		"password":       `{"encrypted": true, "passwordProtected": true, "data": "x"}`,
		"not JSON":       `{"items": [`,
		"not Bitwarden":  `{"secrets": []}`,
		"wrong shape":    `{"items": {"a": 1}}`,
		"not UTF-8":      "\xff\xfe",
		"empty":          "  \n",
		"over the limit": strings.Repeat("a", importer.MaxContentBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := importer.Parse(importer.FormatBitwarden, content, nil)
			e, ok := importer.IsError(err)
			require.True(t, ok, "%v", err)
			assert.NotContains(t, e.Reason, "json:", "no Go internals in the reason")
		})
	}
}

func TestOnePassword(t *testing.T) {
	res, err := importer.Parse(importer.FormatOnePassword, "\ufeff"+sample(t, "1password.csv"), nil)
	require.NoError(t, err)
	got := byLabel(res)
	require.Len(t, got, 3)

	stripe := got["Stripe"]
	assert.Equal(t, service.SecretTypePassword, stripe.Type)
	assert.Equal(t, service.SecretFields{
		"username": "ops@example.test", "password": "s3cret", "url": "https://dashboard.stripe.com", "notes": "main account",
	}, stripe.Fields)
	assert.Equal(t, []string{"billing", "prod"}, stripe.Tags)
	assert.Equal(t, []service.CustomField{
		{Name: "One-time password", Value: "otpauth://totp/s?secret=X", Hidden: true}, // no codes come from this key
		{Name: "Account ID", Value: "acct_9"},
	}, stripe.CustomFields, "favorite and archived aren't values")

	plan := got["Recovery plan"]
	assert.Equal(t, service.SecretTypeSecureNote, plan.Type, "notes only")
	assert.Equal(t, "Call the bank first.", plan.Fields["content"])
	assert.Equal(t, 3, res.Rows[1].Row, "the file's line, header included")

	_, err = importer.Parse(importer.FormatOnePassword, "a,b\n1,2\n", nil)
	_, ok := importer.IsError(err)
	assert.True(t, ok, "no Title column")
}

func TestMappedCSV(t *testing.T) {
	content := sample(t, "generic.csv")

	// No mapping: the headers, for the client to map.
	res, err := importer.Parse(importer.FormatCSV, content, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"Name", "Host", "Port", "User", "Pass", "Owner", "Comment"}, res.Headers)
	assert.Empty(t, res.Rows)

	m := &importer.Mapping{
		Type: service.SecretTypeDBCredential, Label: "name", Tags: "Owner", Rest: true,
		Fields: map[string]string{"host": "Host", "port": "Port", "username": "User", "password": "Pass"},
	}
	res, err = importer.Parse(importer.FormatCSV, content, &importer.Options{Mapping: m})
	require.NoError(t, err)
	got := byLabel(res)
	require.Len(t, got, 3)
	orders := got["Orders DB"]
	assert.Equal(t, service.SecretFields{"host": "db.internal", "port": "5432", "username": "app", "password": "pw1"}, orders.Fields)
	assert.Equal(t, []string{"team-a"}, orders.Tags)
	assert.Equal(t, []service.CustomField{{Name: "Comment", Value: "primary"}}, orders.CustomFields, "the rest, when asked")
	assert.Contains(t, got, "Reports, read-only", "quoted commas")

	for name, bad := range map[string]*importer.Mapping{
		"no type":        {Label: "Name"},
		"no label":       {Type: service.SecretTypeAPIKey},
		"missing column": {Type: service.SecretTypeAPIKey, Label: "Title"},
		"unknown field":  {Type: service.SecretTypeAPIKey, Label: "Name", Fields: map[string]string{"password": "Pass"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := importer.Parse(importer.FormatCSV, content, &importer.Options{Mapping: bad})
			_, ok := importer.IsError(err)
			assert.True(t, ok, "%v", err)
		})
	}
}

func TestUnknownFormat(t *testing.T) {
	_, err := importer.Parse("lastpass", "x", nil)
	_, ok := importer.IsError(err)
	assert.True(t, ok)
}

// Hostile files stop early and cost little (review of #231).
func TestBounds(t *testing.T) {
	tooMany := func(t *testing.T, format importer.Format, content string) {
		t.Helper()
		_, err := importer.Parse(format, content, &importer.Options{EnvMode: importer.EnvAsVariables})
		e, ok := importer.IsError(err)
		require.True(t, ok, "%v", err)
		assert.Contains(t, e.Reason, "more than")
	}
	t.Run("env lines", func(t *testing.T) {
		tooMany(t, importer.FormatEnv, strings.Repeat("junk\n", service.MaxImportRows+5))
	})
	t.Run("a big .env as one file is one secret", func(t *testing.T) {
		var b strings.Builder
		for i := range service.MaxImportRows + 500 {
			fmt.Fprintf(&b, "VAR_%d=%d\n", i, i)
		}
		res, err := importer.Parse(importer.FormatEnv, b.String(), nil)
		require.NoError(t, err)
		assert.Len(t, res.Rows, 1)
		res, err = importer.Parse(importer.FormatEnv, strings.Repeat("junk\n", 100_000), nil)
		require.NoError(t, err, "refused as a file, with the problems bounded")
		assert.Empty(t, res.Rows)
		assert.Len(t, res.Problems, service.MaxImportRows+1)
	})
	t.Run("csv rows", func(t *testing.T) {
		tooMany(t, importer.FormatOnePassword, "Title,Password\n"+strings.Repeat("a,b\n", service.MaxImportRows+5))
	})
	t.Run("csv columns", func(t *testing.T) {
		tooMany(t, importer.FormatCSV, strings.Repeat("a,", importer.MaxColumns+1)+"a\n")
	})
	t.Run("bitwarden items", func(t *testing.T) {
		items := strings.TrimSuffix(strings.Repeat(`{"type":2,"name":"n","notes":"x"},`, service.MaxImportRows+1), ",")
		tooMany(t, importer.FormatBitwarden, `{"items":[`+items+`]}`)
	})

	t.Run("a long multi-line value is linear", func(t *testing.T) {
		content := "A=\"" + strings.Repeat("line\n", 500_000) + "\"\n"
		res, err := importer.Parse(importer.FormatEnv, content, &importer.Options{EnvMode: importer.EnvAsVariables})
		require.NoError(t, err)
		require.Len(t, res.Rows, 1)
		assert.Len(t, res.Rows[0].Input.Fields["key"], 500_000*5)
	})

	t.Run("duplicate names stay within the limit", func(t *testing.T) {
		long := strings.Repeat("n", service.CustomFieldNameMaxLen)
		header := "Title,Password" + strings.Repeat(","+long, 30)
		row := "x,y" + strings.Repeat(",v", 30)
		res, err := importer.Parse(importer.FormatOnePassword, header+"\n"+row+"\n", nil)
		require.NoError(t, err)
		custom := res.Rows[0].Input.CustomFields
		assert.Len(t, custom, service.SecretMaxCustomFields+1, "one past the limit, so the service refuses the row")
		for _, c := range custom {
			assert.LessOrEqual(t, len([]rune(c.Name)), service.CustomFieldNameMaxLen)
		}
		assert.True(t, strings.HasSuffix(custom[12].Name, " 13"))
	})
}
