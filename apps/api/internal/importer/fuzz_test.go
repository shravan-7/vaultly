package importer_test

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/importer"
	"github.com/shravan-7/vaultly/internal/service"
)

// Any file is read or refused with a reason, and what's read keeps to what
// the importer promises the secret service.
func FuzzParse(f *testing.F) {
	for i, name := range []string{"sample-env.txt", "bitwarden.json", "1password.csv", "generic.csv"} {
		f.Add(uint8(i), sample(f, name), true)
	}
	f.Add(uint8(0), "A='\nB=\"\\", false)
	f.Add(uint8(0), strings.Repeat("A", 129)+"=1\n", true) // the service refuses the label
	f.Add(uint8(3), "a,A,b\n1,2,3\n", true)
	f.Fuzz(func(t *testing.T, format uint8, content string, flag bool) {
		opts := &importer.Options{Label: "x"}
		kind := importer.Formats[int(format)%len(importer.Formats)]
		switch kind {
		case importer.FormatEnv:
			if flag {
				opts.EnvMode = importer.EnvAsVariables
			}
		case importer.FormatCSV:
			// The headers first, then a mapping of them, as a client does.
			head, err := importer.Parse(kind, content, nil)
			if err != nil {
				requireReason(t, err)
				return
			}
			require.Empty(t, head.Rows)
			opts.Mapping = &importer.Mapping{
				Type: service.SecretTypePassword, Label: head.Headers[0], Rest: flag,
				Fields: map[string]string{"password": head.Headers[len(head.Headers)-1]},
			}
		case importer.FormatBitwarden, importer.FormatOnePassword:
		}
		res, err := importer.Parse(kind, content, opts)
		if err != nil {
			requireReason(t, err)
			return
		}
		// One more than an import takes may come back: the service refuses it.
		require.LessOrEqual(t, len(res.Rows)+len(res.Problems), service.MaxImportRows+1)
		for i := range res.Rows {
			requireRow(t, &res.Rows[i])
			// A variable's name is kept whole, for the service to refuse:
			// cut, it would be another variable.
			if kind != importer.FormatEnv {
				require.LessOrEqual(t, utf8.RuneCountInString(res.Rows[i].Input.Label), 128)
			}
		}
		for i := range res.Problems {
			require.NotEmpty(t, res.Problems[i].Reason)
		}
	})
}

func requireReason(t *testing.T, err error) {
	t.Helper()
	e, ok := importer.IsError(err)
	require.True(t, ok, "%v", err)
	require.NotEmpty(t, e.Reason)
}

func requireRow(t *testing.T, row *service.ImportRow) {
	t.Helper()
	in := &row.Input
	require.Positive(t, row.Row)
	require.NotContains(t, in.Label, "\n")
	own := service.SecretTypeFields(in.Type)
	require.NotEmpty(t, own)
	for name := range in.Fields {
		require.Contains(t, own, name)
	}
	require.LessOrEqual(t, len(in.CustomFields), service.SecretMaxCustomFields+1)
	taken := make([]string, 0, len(own)+len(in.CustomFields))
	for _, name := range own {
		taken = append(taken, strings.ToLower(name))
	}
	for i := range in.CustomFields {
		c := &in.CustomFields[i]
		name := strings.ToLower(c.Name)
		require.NotEmpty(t, name)
		require.LessOrEqual(t, utf8.RuneCountInString(c.Name), service.CustomFieldNameMaxLen)
		require.False(t, slices.Contains(taken, name), "%q is used twice", c.Name)
		taken = append(taken, name)
	}
}

// API keys exported as .env import as the same values, each under a name of
// its own.
func FuzzEnvRoundTrip(f *testing.F) {
	f.Add("Stripe live key", "sk_live_1", "Stripe live key", "$(rm -rf ~) `x` \"\\\n'")
	f.Add("", " # not a comment", "1", "a\r\nb")
	f.Add("A", "1", "A 2", "2") // A, A_2 and a second A
	f.Fuzz(func(t *testing.T, label1, value1, label2, value2 string) {
		values := []string{value1, value2, "third"}
		secrets := make([]export.Secret, len(values))
		for i, label := range []string{label1, label2, label1} {
			if values[i] == "" || !utf8.ValidString(label) || !utf8.ValidString(values[i]) {
				t.Skip("no secret has this")
			}
			secrets[i] = export.Secret{Label: label, Type: "api_key", Fields: map[string]string{"key": values[i]}}
		}
		file := export.BuildEnv("Vault", secrets, time.Unix(1_800_000_000, 0))
		res, err := importer.Parse(importer.FormatEnv, string(file), &importer.Options{EnvMode: importer.EnvAsVariables})
		require.NoError(t, err)
		require.Empty(t, res.Problems, "%s", file)
		require.Len(t, res.Rows, len(values), "%s", file)
		names := map[string]bool{}
		for i := range res.Rows {
			in := &res.Rows[i].Input
			require.Equal(t, values[i], in.Fields["key"])
			require.False(t, names[in.Label], "%s is used twice", in.Label)
			names[in.Label] = true
		}
	})
}
