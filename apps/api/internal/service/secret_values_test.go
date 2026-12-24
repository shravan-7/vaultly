package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSecretValues(t *testing.T) {
	pem := "-----BEGIN PRIVATE KEY-----\nMIIEabc\nxyz==\n-----END PRIVATE KEY-----"
	for name, c := range map[string]struct {
		kind   SecretType
		fields SecretFields
		want   []string
	}{
		"a password, not its username":   {SecretTypePassword, SecretFields{"username": "root", "password": "p", "notes": "n"}, []string{"p"}},
		"an SSH key, not its passphrase": {SecretTypeSSHKey, SecretFields{"privateKey": pem, "passphrase": "x"}, []string{"-----BEGINPRIVATEKEY-----MIIEabcxyz==-----ENDPRIVATEKEY-----"}},
		"each variable of an env file": {
			SecretTypeEnvFile,
			SecretFields{"content": "# old\nexport A=\"one\"\n\nB = two=2\nEMPTY=\nKEY=\"" + pem + "\""},
			[]string{`"one"`, "one", "two=2", "MIIEabc"},
		},
		"each line of a note":  {SecretTypeSecureNote, SecretFields{"content": " Safe\r\n\n12-34 \n"}, []string{"Safe", "12-34"}},
		"hidden custom fields": {SecretTypeAPIKey, SecretFields{"key": "k", customFieldsKey: `[{"name":"PIN","value":"1","hidden":true},{"name":"Floor","value":"B1","hidden":false}]`}, []string{"k", "1"}},
	} {
		assert.Equal(t, c.want, secretValues(c.kind, c.fields), name)
	}
}

// Adding one variable, or naming one differently, leaves the others known.
func TestHoldsAny_EnvFile(t *testing.T) {
	old := SecretFields{"content": "DB=hunter2\nAPI=abc"}
	holds := func(content string) bool {
		return holdsAny(SecretTypeEnvFile, old, secretValues(SecretTypeEnvFile, SecretFields{"content": content}))
	}
	assert.True(t, holds("DB=hunter2\nAPI=new\nMORE=1"))
	assert.True(t, holds("DATABASE='hunter2'"))
	assert.False(t, holds("DB=new\nAPI=newer"))
	// A comment added, edited or removed changes nothing.
	assert.True(t, holds("DB=hunter2 # rotate me"))
	assert.True(t, holds(`DB="hunter2" # rotated, honest`))
	assert.True(t, holdsAny(SecretTypeEnvFile, SecretFields{"content": "DB=hunter2 # old"}, []string{"hunter2"}))
	assert.True(t, holdsAny(SecretTypeEnvFile, SecretFields{"content": "DB='hunter2'#old"}, []string{"hunter2"}))
	assert.True(t, holdsAny(SecretTypeEnvFile, SecretFields{"content": "DB=pa#ss"}, []string{"pa#ss"}))
}

// The same key saved with other line endings is the same key.
func TestHoldsAny_Whitespace(t *testing.T) {
	key := secretValues(SecretTypeSSHKey, SecretFields{"privateKey": "-----BEGIN-----\r\nabc\r\n-----END-----\r\n"})
	assert.True(t, holdsAny(SecretTypeSSHKey, SecretFields{"privateKey": "-----BEGIN-----\nabc\n-----END-----"}, key))
	assert.True(t, holdsAny(SecretTypePassword, SecretFields{"password": "hunter2 "}, []string{"hunter2"}))
}

// Only a whole BEGIN or END line is skipped, not a value that starts like one.
func TestSecretValues_Dashes(t *testing.T) {
	assert.Equal(t, []string{"-----my-password"},
		secretValues(SecretTypeSecureNote, SecretFields{"content": "-----BEGIN RSA PRIVATE KEY-----\n-----my-password"}))
}
