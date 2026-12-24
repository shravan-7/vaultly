package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

func TestNormalizeOneTimeKey(t *testing.T) {
	uri := "otpauth://totp/Acme:ada?secret=JBSWY3DPEHPK3PXP&issuer=Acme"
	for in, want := range map[string]string{
		"":                          "",
		"JBSWY3DPEHPK3PXP":          "JBSWY3DPEHPK3PXP",
		"jbsw y3dp-ehpk 3pxp==":     "JBSWY3DPEHPK3PXP",
		uri:                         uri,
		uri + "&digits=8&period=60": uri + "&digits=8&period=60",
		uri + "&algorithm=sha256":   uri + "&algorithm=sha256",
		"otpauth://TOTP/x?secret=" + "jbswy3dpehpk3pxp": "otpauth://TOTP/x?secret=jbswy3dpehpk3pxp",
	} {
		got, err := service.NormalizeOneTimeKey(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got)
	}
	for _, in := range []string{
		"123456", "hunter2!", "MFRGG", "https://example.com?secret=JBSWY3DPEHPK3PXP",
		"otpauth://hotp/x?secret=JBSWY3DPEHPK3PXP", "otpauth://totp/x", "steam://JBSWY3DPEHPK3PXP",
		uri + "&digits=12", uri + "&period=0", uri + "&algorithm=MD5",
	} {
		_, err := service.NormalizeOneTimeKey(in)
		assert.ErrorIs(t, err, service.ErrInvalidOneTimeKey, in)
	}
}
