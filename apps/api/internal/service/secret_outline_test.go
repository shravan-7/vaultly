package service_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

// ADR-103: what a secret is for shows before it's revealed; what it is doesn't.

func shown(fields []service.OutlineField) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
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

func TestOutline_HidesAnAddressThatMayOpenSomething(t *testing.T) {
	f := newSecretFixture(t)
	for address, visible := range map[string]bool{
		"https://example.com/login":       true,
		"example.com/login":               true,
		"http://10.0.0.1:8080":            true,
		"https://ops:hunter2@example.com": false,
		"https://example.com/?token=abc":  false,
		"https://example.com/#access=abc": false,
		"https://example.com/%zz":         false,
		"postgres://db.internal/app":      false,
		"otpauth://totp/x":                false,
		"javascript:alert(1)":             false,
	} {
		sec := f.create(t, &service.SecretInput{
			Type: service.SecretTypePassword, Label: address,
			Fields: service.SecretFields{"password": "hunter-22", "url": address},
		})
		fields, err := f.svc.Outline(asOwner(t.Context()), f.ref(sec.ID))
		require.NoError(t, err)
		if visible {
			assert.Equal(t, address, shown(fields)["url"])
		} else {
			assert.Equal(t, "(hidden)", shown(fields)["url"], address)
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
