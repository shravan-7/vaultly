package service_test

import (
	"maps"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

// ADR-103: what a secret is for shows before it's revealed; what it is doesn't.

func shown(fields []service.OutlineField) map[string]string {
	out := map[string]string{}
	for i := range fields {
		f := &fields[i]
		v := "(hidden)"
		if f.Value != nil {
			v = *f.Value
		}
		out[f.Name] = v
	}
	return out
}

func TestOutline_ShowsOnlyWhatIsNotSecret(t *testing.T) {
	f := newSecretFixture(t)
	for name, tc := range map[string]struct {
		in   service.SecretInput
		want map[string]string
	}{
		"password": {
			service.SecretInput{Type: service.SecretTypePassword, Fields: service.SecretFields{
				"username": "ops", "password": "hunter-22", "oneTimeKey": "JBSWY3DPEHPK3PXP", "url": "https://aws.amazon.com/login", "notes": "ask Mira",
			}},
			map[string]string{"username": "ops", "password": "(hidden)", "oneTimeKey": "(hidden)", "url": "https://aws.amazon.com/login", "notes": "(hidden)"},
		},
		"api_key": {
			service.SecretInput{Type: service.SecretTypeAPIKey, Fields: service.SecretFields{"service": "Stripe", "key": "sk_live_1", "environment": "live"}},
			map[string]string{"service": "Stripe", "key": "(hidden)", "environment": "live"},
		},
		"env_file": {
			service.SecretInput{Type: service.SecretTypeEnvFile, Fields: service.SecretFields{"environment": "live", "content": "A=1"}},
			map[string]string{"environment": "live", "content": "(hidden)"},
		},
		"ssh_key": {
			service.SecretInput{Type: service.SecretTypeSSHKey, Fields: service.SecretFields{
				"privateKey": "key", "publicKey": "ssh-ed25519 AAAA", "passphrase": "open", "host": "10.0.0.1", "username": "ubuntu",
			}},
			map[string]string{"privateKey": "(hidden)", "publicKey": "ssh-ed25519 AAAA", "passphrase": "(hidden)", "host": "10.0.0.1", "username": "ubuntu"},
		},
		"db_credential": {
			service.SecretInput{Type: service.SecretTypeDBCredential, Fields: service.SecretFields{
				"host": "db.internal", "port": "5432", "database": "app", "username": "app", "password": "pw", "sslMode": "require", "notes": "n",
			}},
			map[string]string{"host": "db.internal", "port": "5432", "database": "app", "username": "app", "password": "(hidden)", "sslMode": "require", "notes": "(hidden)"},
		},
		"secure_note": {
			service.SecretInput{Type: service.SecretTypeSecureNote, Fields: service.SecretFields{"content": "the safe is 12-34"}},
			map[string]string{"content": "(hidden)"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc.in.Label = name
			sec := f.create(t, &tc.in)
			fields, err := f.svc.Outline(asOwner(t.Context()), f.ref(sec.ID))
			require.NoError(t, err)
			assert.Equal(t, tc.want, shown(fields))
		})
	}
}

func TestOutline_LeavesOutEmptyFieldsAndNamesCustomOnes(t *testing.T) {
	f := newSecretFixture(t)
	in := &service.SecretInput{
		Type: service.SecretTypePassword, Label: "Wifi",
		Fields: service.SecretFields{"username": "", "password": "hunter-22"},
		CustomFields: []service.CustomField{
			{Name: "PIN", Value: "1234", Hidden: true},
			{Name: "Later"},
			{Name: "Region", Value: "eu"}, // not hidden once open, but nobody said it's harmless
		},
	}
	sec := f.create(t, in)
	fields, err := f.svc.Outline(asOwner(t.Context()), f.ref(sec.ID))
	require.NoError(t, err)
	assert.Equal(t, []service.OutlineField{{Name: "password"}, {Name: "PIN", Custom: true}, {Name: "Region", Custom: true}}, fields)
}

// What doesn't look like the thing its field is for stays hidden: it may be a
// whole address with a password in it, pasted in the wrong place.
func TestOutline_HidesWhatMayOpenSomething(t *testing.T) {
	f := newSecretFixture(t)
	required := map[service.SecretType]service.SecretFields{
		service.SecretTypePassword:     {"password": "hunter-22"},
		service.SecretTypeAPIKey:       {"key": "sk_1"},
		service.SecretTypeSSHKey:       {"privateKey": "key"},
		service.SecretTypeDBCredential: {"host": "db", "password": "hunter-22"},
	}
	for _, tc := range []struct {
		t       service.SecretType
		field   string
		visible []string
		hidden  []string
	}{
		{
			service.SecretTypePassword, "url",
			[]string{"https://example.com/login", "example.com/login", "http://10.0.0.1:8080", "https://aws.amazon.com/", "https://example.com/wp-admin/index.php", "https://example.com/Users/Sign_In"},
			[]string{
				"https://ops:hunter2@example.com", "https://example.com/?token=abc", "https://example.com/#access=abc", "https://example.com/%41b",
				"https://hooks.slack.com/services/T0000000/B0000000/XXXXXXXXXXXXXXXXXXXXXXXX", "https://discord.com/api/webhooks/123456789/aBcD-efGh",
				"https://example.com/reset/9f8a7b6c5d", "https://example.com/invite/correct-horse-battery", "https://example.com/i/aB3dE9kQ", "https://api.telegram.org/bot12345:AAF",
				"postgres://db.internal/app", "otpauth://totp/x", "javascript:alert(1)", "ask Mira: hunter2",
			},
		},
		{service.SecretTypePassword, "username", []string{"ops@acme.example", "DOMAIN\\ops"}, []string{"https://ops:pw@example.com", "ops\nhunter2"}},
		{service.SecretTypeAPIKey, "service", []string{"Stripe (EU)"}, []string{"https://hooks.example.com/x"}},
		{
			service.SecretTypeDBCredential, "host",
			[]string{"db.internal", "db.internal:5432", "orders-db", "my_db.acme.internal", "10.0.0.1", "10.0.0.1:5432", "::1", "[fe80::1]:5432"},
			[]string{"postgres://app:hunter2@db/app", "app:hunter2@db", "db.internal/app?password=x", "Server=db;Password=x", "app:hunter2", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMIK7MDENG"},
		},
		{service.SecretTypeDBCredential, "port", []string{"5432"}, []string{"5432?password=x"}},
		{service.SecretTypeDBCredential, "database", []string{"app_live"}, []string{"app?password=x", "postgres://a:b@c/d", "correct horse battery"}},
		{service.SecretTypeDBCredential, "sslMode", []string{"verify-full"}, []string{"require&password=x"}},
		{service.SecretTypeSSHKey, "publicKey", []string{"ssh-ed25519 AAAAC3Nz ops@acme"}, []string{"-----BEGIN OPENSSH PRIVATE KEY-----\nabc", "hunter2"}},
	} {
		for i, values := range [][]string{tc.visible, tc.hidden} {
			for _, value := range values {
				fields := maps.Clone(required[tc.t])
				fields[tc.field] = value
				sec := f.create(t, &service.SecretInput{Type: tc.t, Label: tc.field, Fields: fields})
				got, err := f.svc.Outline(asOwner(t.Context()), f.ref(sec.ID))
				require.NoError(t, err)
				want := []string{value, "(hidden)"}[i]
				assert.Equal(t, want, shown(got)[tc.field], "%s %q", tc.field, value)
			}
		}
	}
}

func TestOutline_OnlyForThoseWhoMayReveal(t *testing.T) {
	f := newSecretFixture(t)
	sec := f.create(t, passwordSecret("Admin console"))
	before := len(f.audit.Entries())
	_, err := f.svc.Outline(asOwner(t.Context()), f.ref(sec.ID))
	require.NoError(t, err)
	assert.Len(t, f.audit.Entries(), before, "looking at an outline isn't opening the secret")

	_, err = f.svc.Outline(asRole(t.Context(), service.RoleViewer, f.user), f.ref(sec.ID))
	require.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.Outline(asOwner(t.Context()), f.ref(uuid.New()))
	require.ErrorIs(t, err, service.ErrSecretNotFound)
}
