package service_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

// Slice 9.2: custom fields ride in the version's encrypted blob, on any
// type, and round-trip through reveal, history and comparison.

func loginWithCustom(custom ...service.CustomField) *service.SecretInput {
	in := passwordSecret("Admin console")
	in.CustomFields = custom
	return in
}

func TestCustomFields_RoundTripAndStayEncrypted(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	sec := f.create(t, loginWithCustom(
		service.CustomField{Name: " Recovery code ", Value: "RC-7731-SECRET", Hidden: true},
		service.CustomField{Name: "Region", Value: "eu-west-1"},
	))

	stored := f.store.Versions(sec.ID)
	require.Len(t, stored, 1)
	assert.NotContains(t, stored[0].FieldsEnc, "RC-7731-SECRET", "no plaintext at rest")
	assert.NotContains(t, stored[0].FieldsEnc, "Recovery code", "names are encrypted too")

	_, fields, err := f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
	require.NoError(t, err)
	standard, custom, err := service.SplitSecretFields(fields)
	require.NoError(t, err)
	assert.Equal(t, "s3cr3t-value", standard["password"])
	assert.NotContains(t, standard, "$custom", "the custom list isn't a field")
	assert.Equal(t, []service.CustomField{
		{Name: "Recovery code", Value: "RC-7731-SECRET", Hidden: true}, // trimmed
		{Name: "Region", Value: "eu-west-1"},
	}, custom, "in the order given")
}

func TestCustomFields_Validation(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	many := make([]service.CustomField, service.SecretMaxCustomFields+1)
	for i := range many {
		many[i] = service.CustomField{Name: "f" + strings.Repeat("x", i), Value: "v"}
	}
	cases := map[string]struct {
		custom []service.CustomField
		field  string
	}{
		"blank name":        {[]service.CustomField{{Name: "  ", Value: "v"}}, "customFields[0].name"},
		"long name":         {[]service.CustomField{{Name: strings.Repeat("n", service.CustomFieldNameMaxLen+1)}}, "customFields[0].name"},
		"name on two lines": {[]service.CustomField{{Name: "a\nb"}}, "customFields[0].name"},
		"a type's field":    {[]service.CustomField{{Name: "Password", Value: "v"}}, "customFields[0].name"},
		"used twice":        {[]service.CustomField{{Name: "PIN", Value: "1"}, {Name: "pin", Value: "2"}}, "customFields[1].name"},
		"oversized value":   {[]service.CustomField{{Name: "Blob", Value: strings.Repeat("a", service.SecretFieldMaxBytes+1)}}, "customFields[0].value"},
		"not UTF-8":         {[]service.CustomField{{Name: "Bytes", Value: "\xff"}}, "customFields[0].value"},
		"too many":          {many, "customFields"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.Create(ctx, f.ws, f.vault, f.user, loginWithCustom(tc.custom...))
			var verr *service.SecretValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, tc.field, verr.Field)
		})
	}
}

func TestCustomFields_UpdateKeepsReplacesAndClears(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	sec := f.create(t, loginWithCustom(service.CustomField{Name: "PIN", Value: "1234", Hidden: true}))
	ref := f.ref(sec.ID)
	custom := func() []service.CustomField {
		t.Helper()
		_, fields, err := f.svc.Reveal(ctx, ref, f.user)
		require.NoError(t, err)
		_, c, err := service.SplitSecretFields(fields)
		require.NoError(t, err)
		return c
	}

	// New values without custom fields: a client that doesn't know them
	// keeps them.
	updated, err := f.svc.Update(ctx, ref, f.user, &service.SecretUpdate{
		Fields: service.SecretFields{"username": "admin", "password": "rotated-value"},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, updated.CurrentVersion)
	assert.Equal(t, []service.CustomField{{Name: "PIN", Value: "1234", Hidden: true}}, custom())

	// Custom fields alone make a version.
	shown := []service.CustomField{{Name: "PIN", Value: "1234", Hidden: false}}
	updated, err = f.svc.Update(ctx, ref, f.user, &service.SecretUpdate{CustomFields: &shown})
	require.NoError(t, err)
	assert.Equal(t, 3, updated.CurrentVersion, "showing a hidden field is a change")

	// The same again is no change.
	updated, err = f.svc.Update(ctx, ref, f.user, &service.SecretUpdate{CustomFields: &shown})
	require.NoError(t, err)
	assert.Equal(t, 3, updated.CurrentVersion)

	none := []service.CustomField{}
	updated, err = f.svc.Update(ctx, ref, f.user, &service.SecretUpdate{CustomFields: &none})
	require.NoError(t, err)
	assert.Equal(t, 4, updated.CurrentVersion)
	assert.Empty(t, custom())
}

func TestCustomFields_RevealOneByName(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	sec := f.create(t, loginWithCustom(service.CustomField{Name: "Recovery code", Value: "RC-1", Hidden: true}))
	ref := f.ref(sec.ID)

	_, fields, err := f.svc.RevealField(ctx, ref, f.user, "Recovery code")
	require.NoError(t, err)
	assert.Equal(t, service.SecretFields{"Recovery code": "RC-1"}, fields)

	_, fields, err = f.svc.RevealField(ctx, ref, f.user, "password")
	require.NoError(t, err)
	assert.Equal(t, service.SecretFields{"password": "s3cr3t-value"}, fields, "a type's own field first")

	_, _, err = f.svc.RevealField(ctx, ref, f.user, "$custom")
	require.ErrorIs(t, err, service.ErrSecretFieldNotFound, "never the raw list")
	_, _, err = f.svc.RevealField(ctx, ref, f.user, "recovery code")
	require.ErrorIs(t, err, service.ErrSecretFieldNotFound, "names match exactly")
}

// A version from before custom fields (no list in its blob) opens with none
// and compares field by field with one that has them.
func TestCustomFields_CompareWithAnOlderVersion(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	sec := f.create(t, passwordSecret("Admin console")) // sealed as before Slice 9.2
	ref := f.ref(sec.ID)
	added := []service.CustomField{{Name: "PIN", Value: "1234", Hidden: true}, {Name: "Region", Value: "eu"}}
	_, err := f.svc.Update(ctx, ref, f.user, &service.SecretUpdate{CustomFields: &added})
	require.NoError(t, err)
	changed := []service.CustomField{{Name: "PIN", Value: "9999", Hidden: true}}
	_, err = f.svc.Update(ctx, ref, f.user, &service.SecretUpdate{CustomFields: &changed})
	require.NoError(t, err)
	versions := f.store.Versions(sec.ID)
	require.Len(t, versions, 3)

	_, old, err := f.svc.GetVersion(ctx, ref, versions[0].ID, f.user, true)
	require.NoError(t, err)
	_, oldCustom, err := service.SplitSecretFields(old)
	require.NoError(t, err)
	assert.Empty(t, oldCustom)

	cmp, err := f.svc.CompareVersions(ctx, ref, versions[0].ID, versions[1].ID, f.user, true)
	require.NoError(t, err)
	custom := map[string]service.FieldDiff{}
	for _, d := range cmp.Fields {
		assert.NotEqual(t, "$custom", d.Name)
		if d.Custom {
			custom[d.Name] = d
		} else {
			assert.Equal(t, service.FieldUnchanged, d.Status, "%s", d.Name)
		}
	}
	require.Len(t, custom, 2)
	assert.Equal(t, service.FieldAdded, custom["PIN"].Status)
	assert.True(t, custom["PIN"].Hidden)
	assert.Equal(t, "1234", *custom["PIN"].To)

	cmp, err = f.svc.CompareVersions(ctx, ref, versions[1].ID, versions[2].ID, f.user, false)
	require.NoError(t, err)
	statuses := map[string]service.FieldStatus{}
	for _, d := range cmp.Fields {
		if d.Custom {
			statuses[d.Name] = d.Status
			assert.Nil(t, d.From, "values only when revealed")
		}
	}
	assert.Equal(t, map[string]service.FieldStatus{"PIN": service.FieldChanged, "Region": service.FieldRemoved}, statuses)

	preview, err := f.svc.PreviewRestore(ctx, ref, versions[0].ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []service.RestoreChange{
		{Name: "PIN", Status: service.FieldRemoved, Custom: true},
	}, preview.Changes)
}

// A blob whose custom list is malformed fails closed, like a tampered one.
func TestCustomFields_MalformedListFailsClosed(t *testing.T) {
	f := newSecretFixture(t)
	ctx := asOwner(t.Context())
	sec := f.create(t, passwordSecret("Admin console"))
	v := f.store.Versions(sec.ID)[0]
	enc, err := service.SealSecretFieldsForTest(f.cipher, sec.ID, v.ID, service.SecretFields{
		"password": "p", "$custom": "not a list",
	})
	require.NoError(t, err)
	f.store.SetFieldsEnc(sec.ID, 1, enc)
	_, _, err = f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
	require.ErrorIs(t, err, service.ErrSecretDecrypt)
}
