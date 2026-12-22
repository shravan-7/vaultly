package handler_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/config"
)

// The admin area's settings say nothing secret (Slice 9.3).
func TestInstanceSettings_NoSecrets(t *testing.T) {
	secrets := []string{
		"resend-key-xyz", "smtp-pass-xyz", "smtp-user-xyz", "google-secret-xyz", "github-secret-xyz",
		"aws-secret-xyz", "aws-access-xyz", "postgres://u:pw-xyz@db/v", "redis://:redis-xyz@r:6379", "master-key-xyz", "jwt-private-xyz",
		"oidc-secret-xyz", "stream-token-xyz", "stream-header-xyz",
	}
	cfg := &config.Config{
		AppWebURL: "https://vault.example.com", SignupMode: "invite", SignupAllowedDomains: []string{"example.com"},
		MailDriver: config.MailDriverSMTP, EmailFromAddress: "vault@example.com", SMTPAddr: "smtp.example.com:587",
		ResendAPIKey: secrets[0], SMTPPassword: secrets[1], SMTPUsername: secrets[2],
		GoogleClientID: "gid", GoogleClientSecret: secrets[3], GitHubClientID: "ghid", GitHubClientSecret: secrets[4],
		ExportStorage: config.ExportStorageS3, S3Bucket: "exports", S3SecretKey: secrets[5], S3AccessKeyID: secrets[6],
		DatabaseURL: secrets[7], RedisURL: secrets[8], VaultMasterKey: secrets[9], JWTPrivateKey: secrets[10], TrashRetentionDays: 30,
		OIDCIssuerURL: "https://sso.example.com", OIDCClientID: "vaultly", OIDCClientSecret: secrets[11],
		OIDCDisplayName: "Acme SSO", SSORequired: true, ShareLinksEnabled: true,
		AuditRetentionDays: 90, AuditStreamURL: "https://siem.example.com/" + secrets[12], AuditStreamHeader: "Authorization: " + secrets[13],
	}
	s := handler.InstanceSettings(cfg, "0.4.0")
	body, err := json.Marshal(s)
	require.NoError(t, err)
	for _, secret := range secrets {
		assert.NotContains(t, string(body), secret)
	}
	assert.Equal(t, "smtp.example.com:587", s.Mail.SMTPServer)
	assert.Equal(t, "exports", s.ExportBucket)
	assert.Equal(t, "http", s.AuditStream)
	assert.Equal(t, 90, s.AuditRetentionDays)
	assert.True(t, s.ShareLinksEnabled)
	assert.Equal(t, []string{"password", "google", "github", "oidc"}, s.SignInProviders)
	require.NotNil(t, s.OIDC)
	assert.Equal(t, "https://sso.example.com", s.OIDC.Issuer)
	assert.True(t, s.OIDC.SSORequired)
	assert.Equal(t, "0.4.0", s.Version)
}
