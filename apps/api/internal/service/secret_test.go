package service_test

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

type secretFixture struct {
	svc     *service.SecretService
	store   *mock.SecretStore
	audit   *mock.AuditStore
	vaults  *mock.VaultStore
	cipher  *crypto.Cipher
	ws      uuid.UUID
	vault   uuid.UUID
	user    uuid.UUID
	vaultSv *service.VaultService
}

func newSecretFixture(t *testing.T) secretFixture {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	cipher, err := crypto.NewCipher(key)
	require.NoError(t, err)

	vaults := mock.NewVaultStore()
	audit := mock.NewAuditStore()
	vaultSvc := service.NewVaultService(vaults, audit, mock.NewTransactor(), nil)
	store := mock.NewSecretStore()
	f := secretFixture{
		svc:     service.NewSecretService(store, vaults, cipher, mock.NewTransactor(), audit),
		audit:   audit,
		vaults:  vaults,
		cipher:  cipher,
		store:   store,
		ws:      uuid.New(),
		user:    uuid.New(),
		vaultSv: vaultSvc,
	}
	v, err := vaultSvc.Create(asOwner(context.Background()), f.ws, f.user, service.VaultInput{Name: "Production"})
	require.NoError(t, err)
	f.vault = v.ID
	return f
}

// ref locates one of the fixture's secrets.
func (f *secretFixture) ref(id uuid.UUID) service.SecretRef {
	return service.SecretRef{WorkspaceID: f.ws, VaultID: f.vault, SecretID: id}
}

func (f *secretFixture) create(t *testing.T, in *service.SecretInput) service.Secret {
	t.Helper()
	sec, err := f.svc.Create(asOwner(t.Context()), f.ws, f.vault, f.user, in)
	require.NoError(t, err)
	return sec
}

func passwordSecret(label string) *service.SecretInput {
	return &service.SecretInput{
		Type: service.SecretTypePassword, Label: label,
		Fields: service.SecretFields{"username": "admin", "password": "s3cr3t-value"},
	}
}

// Every type round-trips: encrypted at rest, decrypted only on reveal, with
// absent optional fields filled in as "".
func TestSecret_AllTypesRoundTrip(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	cases := map[service.SecretType]service.SecretFields{
		service.SecretTypePassword:     {"username": "admin", "password": "pw-123", "url": "https://x.test"},
		service.SecretTypeAPIKey:       {"service": "Stripe", "key": "sk_live_abc"},
		service.SecretTypeEnvFile:      {"environment": "staging", "content": "A=1\nB=2\n"},
		service.SecretTypeSSHKey:       {"privateKey": "-----BEGIN OPENSSH PRIVATE KEY-----\nxyz", "host": "10.0.0.1"},
		service.SecretTypeDBCredential: {"host": "db.test", "port": "5432", "username": "app", "password": "dbpw"},
		service.SecretTypeSecureNote:   {"content": "Safe combination: 12-34-56\nBehind the painting."},
	}
	for typ, fields := range cases {
		t.Run(string(typ), func(t *testing.T) {
			sec, err := f.svc.Create(ctx, f.ws, f.vault, f.user, &service.SecretInput{Type: typ, Label: string(typ) + " secret", Fields: fields})
			require.NoError(t, err)
			assert.Equal(t, typ, sec.Type)
			assert.Equal(t, 1, sec.CurrentVersion)
			assert.Equal(t, service.EnvOther, sec.EnvironmentTag, "environment defaults to other")
			assert.Equal(t, service.SecretStatusActive, sec.Status)

			stored := f.store.Versions(sec.ID)
			require.Len(t, stored, 1)
			for _, v := range fields {
				assert.NotContains(t, stored[0].FieldsEnc, v, "no plaintext at rest")
			}

			got, revealed, err := f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
			require.NoError(t, err)
			assert.Equal(t, sec.ID, got.ID)
			for k, v := range fields {
				assert.Equal(t, v, revealed[k])
			}
			for k, v := range revealed {
				if _, given := fields[k]; !given {
					assert.Empty(t, v, "absent optional field %q is stored empty", k)
				}
			}
		})
	}
}

func TestSecret_CreateValidation(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(context.Background())
	past := time.Now().Add(-time.Minute)
	cases := map[string]struct {
		in    service.SecretInput
		field string
	}{
		"unknown type":      {service.SecretInput{Type: "note", Label: "x", Fields: service.SecretFields{}}, "type"},
		"blank label":       {service.SecretInput{Type: "password", Label: " ", Fields: service.SecretFields{"password": "p"}}, "label"},
		"long label":        {service.SecretInput{Type: "password", Label: strings.Repeat("l", 129), Fields: service.SecretFields{"password": "p"}}, "label"},
		"long description":  {service.SecretInput{Type: "password", Label: "x", Description: strings.Repeat("d", 1001), Fields: service.SecretFields{"password": "p"}}, "description"},
		"missing fields":    {service.SecretInput{Type: "password", Label: "x"}, "fields"},
		"missing required":  {service.SecretInput{Type: "password", Label: "x", Fields: service.SecretFields{"username": "u"}}, "fields.password"},
		"blank required":    {service.SecretInput{Type: "api_key", Label: "x", Fields: service.SecretFields{"key": "  "}}, "fields.key"},
		"unknown field":     {service.SecretInput{Type: "password", Label: "x", Fields: service.SecretFields{"password": "p", "pin": "1"}}, "fields.pin"},
		"oversized field":   {service.SecretInput{Type: "env_file", Label: "x", Fields: service.SecretFields{"content": strings.Repeat("a", service.SecretFieldMaxBytes+1)}}, "fields.content"},
		"bad environment":   {service.SecretInput{Type: "password", Label: "x", EnvironmentTag: "prod", Fields: service.SecretFields{"password": "p"}}, "environmentTag"},
		"bad tag":           {service.SecretInput{Type: "password", Label: "x", Tags: []string{"has space"}, Fields: service.SecretFields{"password": "p"}}, "tags"},
		"expiry in past":    {service.SecretInput{Type: "password", Label: "x", ExpiresAt: &past, Fields: service.SecretFields{"password": "p"}}, "expiresAt"},
		"type-wrong fields": {service.SecretInput{Type: "ssh_key", Label: "x", Fields: service.SecretFields{"password": "p"}}, "fields.password"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.Create(ctx, f.ws, f.vault, f.user, &tc.in)
			require.ErrorIs(t, err, service.ErrInvalidSecret)
			var verr *service.SecretValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, tc.field, verr.Field)
		})
	}
}

func TestNormalizeTags(t *testing.T) {
	tags, err := service.NormalizeTags([]string{" Billing ", "billing", "prod-eu", "v1.2_x"})
	require.NoError(t, err)
	assert.Equal(t, []string{"billing", "prod-eu", "v1.2_x"}, tags, "trimmed, lowercased, deduplicated in order")

	many := make([]string, 21)
	for i := range many {
		many[i] = "t" + strings.Repeat("x", i)
	}
	_, err = service.NormalizeTags(many)
	require.ErrorIs(t, err, service.ErrInvalidSecret)
	for _, bad := range []string{"", "-lead", "a b", strings.Repeat("x", 33), "émoji"} {
		_, err = service.NormalizeTags([]string{bad})
		require.ErrorIsf(t, err, service.ErrInvalidSecret, "tag %q", bad)
	}
}

// Editing values creates a new version and keeps the old one; editing only
// metadata, or saving identical values, doesn't.
func TestSecret_UpdateVersioning(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	sec := f.create(t, passwordSecret("Admin login"))

	label := "Admin login (rotated)"
	got, err := f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{Label: &label, TagsSet: true, Tags: []string{"Ops"}})
	require.NoError(t, err)
	assert.Equal(t, 1, got.CurrentVersion, "metadata edits don't version")
	assert.Equal(t, label, got.Label)
	assert.Equal(t, []string{"ops"}, got.Tags)

	same := service.SecretFields{"username": "admin", "password": "s3cr3t-value"}
	got, err = f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{Fields: same})
	require.NoError(t, err)
	assert.Equal(t, 1, got.CurrentVersion, "unchanged values don't version")

	next := service.SecretFields{"username": "admin", "password": "n3w-value"}
	got, err = f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{Fields: next})
	require.NoError(t, err)
	assert.Equal(t, 2, got.CurrentVersion)
	versions := f.store.Versions(sec.ID)
	require.Len(t, versions, 2, "history is kept")
	assert.Equal(t, []int{1, 2}, []int{versions[0].Number, versions[1].Number})

	_, revealed, err := f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
	require.NoError(t, err)
	assert.Equal(t, "n3w-value", revealed["password"])

	_, err = f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{Fields: service.SecretFields{"key": "x"}})
	require.ErrorIs(t, err, service.ErrInvalidSecret, "fields must match the secret's (immutable) type")
}

func TestSecret_Expiry(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	in := passwordSecret("Expiring")
	future := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	in.ExpiresAt = &future
	sec := f.create(t, in)
	require.NotNil(t, sec.ExpiresAt)
	assert.True(t, future.Equal(*sec.ExpiresAt))

	got, err := f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{SetExpiresAt: true})
	require.NoError(t, err)
	assert.Nil(t, got.ExpiresAt, "an explicit null clears the expiry")

	past := time.Now().Add(-time.Hour)
	_, err = f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{SetExpiresAt: true, ExpiresAt: &past})
	require.ErrorIs(t, err, service.ErrInvalidSecret)
}

// A ciphertext is bound to its secret: copied into another secret's row it
// fails to decrypt instead of revealing the wrong secret's values.
func TestSecret_CiphertextIsBoundToItsSecret(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	a := f.create(t, passwordSecret("A"))
	b := f.create(t, passwordSecret("B"))

	f.store.SetFieldsEnc(b.ID, 1, f.store.Versions(a.ID)[0].FieldsEnc)
	_, _, err := f.svc.Reveal(ctx, f.ref(b.ID), f.user)
	require.ErrorIs(t, err, service.ErrSecretDecrypt)

	f.store.SetFieldsEnc(a.ID, 1, "dGFtcGVyZWQ=")
	_, _, err = f.svc.Reveal(ctx, f.ref(a.ID), f.user)
	require.ErrorIs(t, err, service.ErrSecretDecrypt)
}

func TestSecret_ScopedToVaultAndWorkspace(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	sec := f.create(t, passwordSecret("Scoped"))
	other, err := f.vaultSv.Create(ctx, f.ws, f.user, service.VaultInput{Name: "Staging"})
	require.NoError(t, err)

	_, err = f.svc.Get(ctx, service.SecretRef{WorkspaceID: f.ws, VaultID: other.ID, SecretID: sec.ID})
	require.ErrorIs(t, err, service.ErrSecretNotFound, "a secret is only reachable through its own vault")
	_, _, err = f.svc.Reveal(ctx, service.SecretRef{WorkspaceID: f.ws, VaultID: other.ID, SecretID: sec.ID}, f.user)
	require.ErrorIs(t, err, service.ErrSecretNotFound)

	_, err = f.svc.Get(ctx, service.SecretRef{WorkspaceID: uuid.New(), VaultID: f.vault, SecretID: sec.ID})
	require.ErrorIs(t, err, service.ErrVaultNotFound, "another workspace can't reach the vault")

	require.NoError(t, f.vaultSv.Delete(ctx, f.ws, f.vault, f.user))
	_, _, err = f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
	require.ErrorIs(t, err, service.ErrVaultNotFound, "a deleted vault takes its secrets with it")
}

func TestSecret_TrashAndRestore(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	keep := f.create(t, passwordSecret("Keep"))
	trash := f.create(t, passwordSecret("Trash me"))

	require.NoError(t, f.svc.Trash(ctx, f.ref(trash.ID), f.user))
	require.ErrorIs(t, f.svc.Trash(ctx, f.ref(trash.ID), f.user), service.ErrSecretNotFound)

	page, err := f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{}, 20, 0)
	require.NoError(t, err)
	require.Len(t, page.Secrets, 1, "trashed secrets are hidden by default")
	assert.Equal(t, keep.ID, page.Secrets[0].ID)

	page, err = f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{Status: service.SecretStatusTrashed}, 20, 0)
	require.NoError(t, err)
	require.Len(t, page.Secrets, 1)
	assert.Equal(t, trash.ID, page.Secrets[0].ID)

	label := "edit"
	_, err = f.svc.Update(ctx, f.ref(trash.ID), f.user, &service.SecretUpdate{Label: &label})
	require.ErrorIs(t, err, service.ErrSecretNotFound, "trashed secrets can't be edited")

	restored, err := f.svc.Restore(ctx, f.ref(trash.ID), f.user)
	require.NoError(t, err)
	assert.Equal(t, service.SecretStatusActive, restored.Status)
}

func TestSecret_ListFilters(t *testing.T) {
	ctx := asOwner(context.Background())
	f := newSecretFixture(t)
	f.create(t, &service.SecretInput{Type: "api_key", Label: "Stripe", Tags: []string{"billing", "prod"}, EnvironmentTag: "production", Fields: service.SecretFields{"key": "k"}})
	f.create(t, &service.SecretInput{Type: "api_key", Label: "Sentry", Tags: []string{"monitoring"}, EnvironmentTag: "staging", Fields: service.SecretFields{"key": "k"}})
	f.create(t, &service.SecretInput{Type: "password", Label: "Admin", Description: "billing portal", Tags: []string{"billing"}, Fields: service.SecretFields{"password": "p"}})

	count := func(filter service.SecretFilter) int {
		page, err := f.svc.List(ctx, f.ws, f.vault, &filter, 20, 0)
		require.NoError(t, err)
		return page.Total
	}
	assert.Equal(t, 3, count(service.SecretFilter{}))
	assert.Equal(t, 2, count(service.SecretFilter{Type: "api_key"}))
	assert.Equal(t, 1, count(service.SecretFilter{EnvironmentTag: "staging"}))
	assert.Equal(t, 2, count(service.SecretFilter{Tags: []string{"Billing"}}))
	assert.Equal(t, 1, count(service.SecretFilter{Tags: []string{"billing", "prod"}}), "tags match all")
	assert.Equal(t, 2, count(service.SecretFilter{Search: "BILL"}), "search covers label, description and tags")
	assert.Equal(t, 1, count(service.SecretFilter{Search: "monitor"}), "search matches tags")

	_, err := f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{Type: "note"}, 20, 0)
	require.ErrorIs(t, err, service.ErrInvalidSecret)
	_, err = f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{Status: "deleted"}, 20, 0)
	require.ErrorIs(t, err, service.ErrInvalidSecret)
}
