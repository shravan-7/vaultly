package config

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// testEnv is the AppEnv value used by the fixtures below; held in a const so the
// "development" literal stays under goconst's repeat threshold alongside its use
// in validate().
const testEnv = "development"

// validConfig returns a Config that passes every validate() check. Tests mutate
// one field to assert a specific validation rule.
func validConfig() *Config {
	return &Config{
		DatabaseURL:    "postgres://x",
		RedisURL:       "redis://x",
		JWTPrivateKey:  "x",
		JWTPublicKey:   "x",
		VaultMasterKey: testVaultKey,
		AppEnv:         testEnv,
		// Required allowlist (credentials CORS) — no default.
		CORSAllowedOrigins:     []string{"http://localhost:3000"},
		RateLimitAuthRPM:       10,
		RateLimitUserRPM:       300,
		RateLimitTokenRPM:      600,
		RateLimitTokenFailRPM:  120,
		RateLimitStreams:       10,
		LoginMaxFailedAttempts: 5,
		LoginLockoutMinutes:    15,
		EmailInviteTTLHours:    48,
		TrashRetentionDays:     30,
		ExportStorage:          ExportStorageLocal,
		ExportDir:              "./data/exports",
		// OWASP Argon2id defaults — within the validated range.
		Argon2MemoryKiB:   19456,
		Argon2Iterations:  2,
		Argon2Parallelism: 1,
		// Mail defaults (ADR-040).
		AppWebURL:        "http://localhost:3000",
		MailDriver:       MailDriverSMTP,
		EmailFromAddress: "no-reply@vaultly.localhost",
		SMTPAddr:         "localhost:1025",
		SMTPTLS:          SMTPTLSNone,
		SignupMode:       SignupOpen,
	}
}

// Email links need a real web origin, https outside development, and a real
// sender outside development (ADR-040, ADR-056).
func TestValidate_MailSettings(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		want   error
	}{
		{"dev defaults", func(*Config) {}, nil},
		{"https origin with a trailing slash", func(c *Config) { c.AppWebURL = "https://app.vaultly.com/" }, nil},
		{"production on resend over https", func(c *Config) {
			c.AppEnv, c.MailDriver, c.AppWebURL = AppEnvProduction, MailDriverResend, "https://app.vaultly.com"
			c.EmailFromAddress = "no-reply@vaultly.com"
		}, nil},
		{"resend with the local default sender", func(c *Config) { c.MailDriver = MailDriverResend }, errDefaultEmailFrom},
		{"web url with credentials", func(c *Config) { c.AppWebURL = "https://evil.test@app.vaultly.com" }, errInvalidWebURL},
		{"relative web url", func(c *Config) { c.AppWebURL = "/app" }, errInvalidWebURL},
		{"web url with a path", func(c *Config) { c.AppWebURL = "https://vaultly.com/app" }, errInvalidWebURL},
		{"web url with a query", func(c *Config) { c.AppWebURL = "https://vaultly.com?x=1" }, errInvalidWebURL},
		{"other scheme", func(c *Config) { c.AppWebURL = "javascript://x" }, errInvalidWebURL},
		{"plain http outside development", func(c *Config) {
			c.AppEnv, c.MailDriver, c.EmailFromAddress = AppEnvStaging, MailDriverResend, "no-reply@vaultly.com"
		}, errInvalidWebURL},
		{"unknown driver", func(c *Config) { c.MailDriver = "sendmail" }, errInvalidMailDriver},
		{"smtp in production with TLS", func(c *Config) {
			c.AppEnv, c.AppWebURL, c.SMTPTLS = AppEnvProduction, "https://app.vaultly.com", SMTPTLSStartTLS
			c.EmailFromAddress = "no-reply@vaultly.com"
		}, nil},
		{"smtp in production with the local default sender", func(c *Config) {
			c.AppEnv, c.AppWebURL, c.SMTPTLS = AppEnvProduction, "https://app.vaultly.com", SMTPTLSStartTLS
		}, errDefaultEmailFrom},
		{"from address with a display name", func(c *Config) { c.EmailFromAddress = "Vaultly <a@b.co>" }, errMissingEmailFrom},
		{"empty from address", func(c *Config) { c.EmailFromAddress = "" }, errMissingEmailFrom},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfig()
			tc.mutate(c)
			if tc.want == nil {
				assert.NoError(t, validate(c))
				return
			}
			assert.ErrorIs(t, validate(c), tc.want)
		})
	}
}

// SMTP works anywhere (ADR-056), but plaintext only in development unless the
// operator opts in, and credentials come in pairs.
func TestValidate_SMTPSettings(t *testing.T) {
	prod := func(c *Config) {
		c.AppEnv, c.AppWebURL, c.EmailFromAddress = AppEnvProduction, "https://vaultly.example.com", "vaultly@example.com"
	}
	cases := []struct {
		name   string
		mutate func(*Config)
		want   error
	}{
		{"plaintext in development", func(*Config) {}, nil},
		{"starttls with credentials in production", func(c *Config) {
			prod(c)
			c.SMTPTLS, c.SMTPUsername, c.SMTPPassword = SMTPTLSStartTLS, "vaultly", "secret"
		}, nil},
		{"implicit tls in production", func(c *Config) { prod(c); c.SMTPTLS = SMTPTLSImplicit }, nil},
		{"plaintext in production", func(c *Config) { prod(c); c.SMTPTLS = SMTPTLSNone }, errSMTPInsecure},
		{"plaintext in production, opted in", func(c *Config) {
			prod(c)
			c.SMTPTLS, c.SMTPAllowInsecure = SMTPTLSNone, true
		}, nil},
		{"unknown tls mode", func(c *Config) { c.SMTPTLS = "ssl" }, errInvalidSMTPTLS},
		{"username without password", func(c *Config) { c.SMTPUsername = "vaultly" }, errSMTPAuthHalfSet},
		{"address without a port", func(c *Config) { c.SMTPAddr = "mail.example.com" }, errInvalidSMTPAddr},
		{"credentials over plaintext to a remote server", func(c *Config) {
			c.SMTPAddr, c.SMTPUsername, c.SMTPPassword = "relay.internal:25", "vaultly", "secret"
		}, errSMTPAuthPlaintext},
		{"credentials over plaintext to another loopback address", func(c *Config) {
			c.SMTPAddr, c.SMTPUsername, c.SMTPPassword = "127.0.0.2:25", "vaultly", "secret"
		}, errSMTPAuthPlaintext},
		{"credentials over plaintext to localhost", func(c *Config) {
			c.SMTPUsername, c.SMTPPassword = "vaultly", "secret"
		}, nil},
		{"tls mode ignored with resend", func(c *Config) {
			prod(c)
			c.MailDriver, c.SMTPTLS = MailDriverResend, "nonsense"
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfig()
			tc.mutate(c)
			if tc.want == nil {
				assert.NoError(t, validate(c))
				return
			}
			assert.ErrorIs(t, validate(c), tc.want)
		})
	}
}

// SMTP_TLS defaults to none in development (Mailpit) and starttls elsewhere.
func TestLoad_SMTPTLSDefault(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("SMTP_TLS", "")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, SMTPTLSNone, cfg.SMTPTLS)

	t.Setenv("APP_ENV", AppEnvStaging)
	t.Setenv("APP_WEB_URL", "https://vaultly.example.com")
	t.Setenv("EMAIL_FROM_ADDRESS", "vaultly@example.com")
	cfg, err = Load()
	require.NoError(t, err)
	assert.Equal(t, SMTPTLSStartTLS, cfg.SMTPTLS)
}

// SIGNUP_MODE is open by default and must be a known mode;
// SIGNUP_ALLOWED_DOMAINS is a lower-cased list of bare domains (ADR-056).
func TestLoad_SignupSettings(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("SIGNUP_MODE", "")
	t.Setenv("SIGNUP_ALLOWED_DOMAINS", "")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, SignupOpen, cfg.SignupMode)
	assert.Empty(t, cfg.SignupAllowedDomains)

	t.Setenv("SIGNUP_MODE", "invite")
	t.Setenv("SIGNUP_ALLOWED_DOMAINS", " Example.com, ops.example.org ,")
	cfg, err = Load()
	require.NoError(t, err)
	assert.Equal(t, SignupInvite, cfg.SignupMode)
	assert.Equal(t, []string{"example.com", "ops.example.org"}, cfg.SignupAllowedDomains)

	t.Setenv("SIGNUP_MODE", "private")
	_, err = Load()
	require.ErrorIs(t, err, errInvalidSignupMode)

	t.Setenv("SIGNUP_MODE", "closed")
	for _, bad := range []string{"@example.com", "https://example.com", "localhost", ".example.com", "example.com."} {
		t.Setenv("SIGNUP_ALLOWED_DOMAINS", bad)
		_, err = Load()
		assert.ErrorIsf(t, err, errInvalidSignupDomain, "%q", bad)
	}
}

func TestValidate_AcceptsOWASPDefaults(t *testing.T) {
	assert.NoError(t, validate(validConfig()))
}

func TestConfig_IsProduction(t *testing.T) {
	c := validConfig() // AppEnv == development
	assert.False(t, c.IsProduction())
	c.AppEnv = AppEnvProduction
	assert.True(t, c.IsProduction())
}

// APP_CORS_ORIGINS is required: credentials mode is on, so an unset allowlist
// must fail fast rather than fall back to an implicit default.
func TestValidate_RequiresCORSOrigins(t *testing.T) {
	c := validConfig()
	c.CORSAllowedOrigins = nil
	assert.ErrorIs(t, validate(c), errMissingCORSOrigins)
}

func TestValidate_RejectsOutOfRangeArgon2Params(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"memory zero", func(c *Config) { c.Argon2MemoryKiB = 0 }},
		{"memory too large", func(c *Config) { c.Argon2MemoryKiB = 1<<20 + 1 }},
		{"iterations zero", func(c *Config) { c.Argon2Iterations = 0 }},
		{"iterations too high", func(c *Config) { c.Argon2Iterations = 11 }},
		{"parallelism zero", func(c *Config) { c.Argon2Parallelism = 0 }},
		{"parallelism too high", func(c *Config) { c.Argon2Parallelism = 17 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfig()
			tc.mutate(c)
			assert.ErrorIs(t, validate(c), errInvalidArgon2Params)
		})
	}
}

// baseEnv is the minimal env Load() needs to pass validation. Each Load test
// copies it and adds its own variable, so the required-var literals appear once
// here instead of in every test (goconst flags them past three occurrences).
func baseEnv() map[string]string {
	return map[string]string{
		"APP_ENV":          testEnv,
		"APP_CORS_ORIGINS": "http://localhost:3000",
		"DATABASE_URL":     "postgres://x",
		"REDIS_URL":        "redis://x",
		"JWT_PRIVATE_KEY":  "x",
		"JWT_PUBLIC_KEY":   "x",
		"VAULT_MASTER_KEY": testVaultKey,
		// GitHub Actions sets GITHUB_API_URL (and the runner may set
		// GITHUB_URL) for every job; here they're Vaultly's development-only
		// GitHub overrides, so the tests clear them (ADR-054).
		"GITHUB_API_URL": "",
		"GITHUB_URL":     "",
	}
}

// testVaultKey is a well-formed (and obviously fake) 64-hex master key.
const testVaultKey = "abababababababababababababababababababababababababababababababab"

func TestValidate_VaultMasterKeyFormat(t *testing.T) {
	for _, bad := range []string{
		"x",
		"ababababababababababababababababababababababababababababababab",   // 31 bytes
		"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", // not hex
		"q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=",                     // base64, 32 bytes
	} {
		cfg := validConfig()
		cfg.VaultMasterKey = bad
		err := validate(cfg)
		require.ErrorIs(t, err, errInvalidVaultMasterKey)
		if len(bad) > 8 {
			assert.NotContains(t, err.Error(), bad, "the key must never appear in the error")
		}
	}
	cfg := validConfig()
	cfg.VaultMasterKey = ""
	require.ErrorIs(t, validate(cfg), errMissingVaultMasterKey)
}

// TRASH_RETENTION_DAYS: at least a day, at most ten years (Slice 6.5).
func TestValidate_TrashRetention(t *testing.T) {
	for _, days := range []int{1, 30, 3650} {
		cfg := validConfig()
		cfg.TrashRetentionDays = days
		require.NoError(t, validate(cfg), days)
	}
	for _, days := range []int{0, -1, 3651} {
		cfg := validConfig()
		cfg.TrashRetentionDays = days
		require.ErrorIs(t, validate(cfg), errInvalidTrashRetention, days)
	}
}

// The audit log's retention and where it's streamed (Slice 10.4).
func TestValidate_MetricsAddresses(t *testing.T) {
	for addr, ok := range map[string]bool{
		"": true, ":9464": true, "127.0.0.1:9464": true, "[::1]:9464": true,
		"9464": false, "127.0.0.1": false, ":99999": false, ":metrics": false,
	} {
		api, worker := validConfig(), validConfig()
		api.APIMetricsAddr, worker.WorkerMetricsAddr = addr, addr
		for _, cfg := range []*Config{api, worker} {
			if err := validate(cfg); ok {
				require.NoError(t, err, addr)
			} else {
				require.ErrorIs(t, err, errInvalidMetricsAddr, addr)
			}
		}
	}
}

func TestValidate_Audit(t *testing.T) {
	for _, days := range []int{0, 30, 36500} {
		cfg := validConfig()
		cfg.AuditRetentionDays = days
		require.NoError(t, validate(cfg), days)
	}
	for _, days := range []int{-1, 1, 29, 36501} {
		cfg := validConfig()
		cfg.AuditRetentionDays = days
		require.ErrorIs(t, validate(cfg), errInvalidAuditRetention, days)
	}
	for _, c := range []struct {
		url, header string
		want        error
	}{
		{"https://siem.example.com/in?x=1", "Authorization: Splunk abc", nil},
		{"http://collector:8080", "", nil},
		{"syslog+tls://logs.example.com", "", nil},
		{"syslog+tls://logs.example.com:6514", "", nil},
		{"siem.example.com", "", errInvalidAuditStreamURL},
		{"syslog://logs.example.com", "", errInvalidAuditStreamURL},
		{"syslog+tls://logs.example.com/path", "", errInvalidAuditStreamURL},
		{"https://", "", errInvalidAuditStreamURL},
		{"syslog+tls://logs.example.com", "Authorization: x", errInvalidAuditHeader},
		{"https://siem.example.com", "no colon", errInvalidAuditHeader},
		{"https://siem.example.com", "Bad Name: x", errInvalidAuditHeader},
		{"https://siem.example.com", "X-Token:", errInvalidAuditHeader},
		{"https://siem.example.com", "Host: x", errInvalidAuditHeader},
		{"https://siem.example.com:70000", "", errInvalidAuditStreamURL},
		{"", "Authorization: x", errInvalidAuditHeader},
	} {
		cfg := validConfig()
		cfg.AuditStreamURL, cfg.AuditStreamHeader = c.url, c.header
		err := validate(cfg)
		if c.want == nil {
			require.NoError(t, err, c.url)
			continue
		}
		require.ErrorIs(t, err, c.want, "%s %s", c.url, c.header)
	}
}

// Several master keys (Slice 6.4): VAULT_MASTER_KEYS adds keys by id and
// VAULT_MASTER_KEY_ID picks the one that seals.
func TestValidate_MasterKeyRing(t *testing.T) {
	const key2 = "cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"

	cfg := validConfig()
	ring, err := cfg.MasterKeyRing()
	require.NoError(t, err)
	assert.Equal(t, crypto.KeyID(1), ring.Active(), "VAULT_MASTER_KEY alone seals as key 1")

	cfg.VaultMasterKeys, cfg.VaultMasterKeyID = "2:"+key2, 2
	require.NoError(t, validate(cfg))
	ring, err = cfg.MasterKeyRing()
	require.NoError(t, err)
	assert.Equal(t, []crypto.KeyID{1, 2}, ring.IDs())
	assert.Equal(t, crypto.KeyID(2), ring.Active())

	cfg.VaultMasterKey = "" // key 1 retired
	require.NoError(t, validate(cfg))

	for name, mutate := range map[string]func(*Config){
		"a list without an active id": func(c *Config) { c.VaultMasterKeyID = 0 },
		"an active id not configured": func(c *Config) { c.VaultMasterKeyID = 3 },
		"a malformed list":            func(c *Config) { c.VaultMasterKeys = key2 },
	} {
		bad := *cfg
		mutate(&bad)
		err := validate(&bad)
		require.ErrorIs(t, err, errInvalidMasterKeyRing, name)
		assert.NotContains(t, err.Error(), key2, "%s: never echoes a key", name)
	}
	none := *cfg
	none.VaultMasterKeys = ""
	require.ErrorIs(t, validate(&none), errMissingVaultMasterKey)
}

// TestLoad_PopulatesArgon2ParamsFromEnv confirms the env library deserialises
// env strings into the unsigned Argon2 fields (uint32/uint8). This is the
// reason the fields are typed unsigned — so no narrowing conversion is needed
// at the wiring boundary. Negative or out-of-range uint8 values are rejected at
// parse time.
func TestLoad_PopulatesArgon2ParamsFromEnv(t *testing.T) {
	env := baseEnv()
	env["ARGON2_MEMORY_KIB"] = "32768"
	env["ARGON2_ITERATIONS"] = "3"
	env["ARGON2_PARALLELISM"] = "4"
	for k, v := range env {
		t.Setenv(k, v)
	}

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, uint32(32768), cfg.Argon2MemoryKiB)
	assert.Equal(t, uint32(3), cfg.Argon2Iterations)
	assert.Equal(t, uint8(4), cfg.Argon2Parallelism)
}

func TestParseTrustedProxies(t *testing.T) {
	t.Run("empty falls back to the loopback default", func(t *testing.T) {
		assert.Equal(t, DefaultTrustedProxies, parseTrustedProxies(""))
	})
	t.Run("only blanks fall back to the loopback default", func(t *testing.T) {
		assert.Equal(t, DefaultTrustedProxies, parseTrustedProxies("  ,  , "))
	})
	t.Run("splits and trims a comma-separated list", func(t *testing.T) {
		assert.Equal(t,
			[]string{"10.0.0.0/8", "192.168.0.1"},
			parseTrustedProxies(" 10.0.0.0/8 , 192.168.0.1 "),
		)
	})
}

func TestLoad_TrustedProxiesFromEnv(t *testing.T) {
	env := baseEnv()
	env["TRUSTED_PROXIES"] = "10.0.0.0/8, 192.168.0.1"
	for k, v := range env {
		t.Setenv(k, v)
	}

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"10.0.0.0/8", "192.168.0.1"}, cfg.TrustedProxies)
}

func TestLoad_TrustedProxiesDefaultsToLoopback(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, DefaultTrustedProxies, cfg.TrustedProxies)
}

// Load rejects a missing APP_CORS_ORIGINS end-to-end (env → parse → validate).
func TestLoad_RequiresCORSOrigins(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("APP_CORS_ORIGINS", "")

	_, err := Load()
	assert.ErrorIs(t, err, errMissingCORSOrigins)
}

// TestLoad_AppliesDefaultsForOptionalVars confirms the envDefault tags are
// honored end-to-end through Load(): with only the required vars set and every
// optional var forced to empty, each optional field falls back to its documented
// default. Guards against an envDefault being silently dropped — which would
// zero the field and (for APP_PORT and the Argon2 params) break startup or
// hashing. Empty-string is treated as unset for fields that have an envDefault,
// so clearing via t.Setenv(name, "") is robust against the ambient shell env.
func TestLoad_AppliesDefaultsForOptionalVars(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	for _, name := range []string{
		"APP_ENV", "APP_PORT",
		"JWT_ACCESS_TOKEN_TTL_MINUTES", "JWT_ACCESS_TOKEN_TTL_SECONDS", "JWT_REFRESH_TOKEN_TTL_DAYS", "JWT_ISSUER",
		"DATABASE_MAX_OPEN_CONNS", "DATABASE_MAX_IDLE_CONNS", "DATABASE_CONN_MAX_LIFETIME_MINUTES",
		"REDIS_MAX_RETRIES", "REDIS_POOL_SIZE", "RATE_LIMIT_AUTH_RPM", "RATE_LIMIT_USER_RPM", "RATE_LIMIT_FREE_RPM", "RATE_LIMIT_TOKEN_RPM", "RATE_LIMIT_TOKEN_FAIL_RPM",
		"LOGIN_MAX_FAILED_ATTEMPTS", "LOGIN_LOCKOUT_MINUTES",
		"ARGON2_MEMORY_KIB", "ARGON2_ITERATIONS", "ARGON2_PARALLELISM",
		"APP_WEB_URL", "MAIL_DRIVER", "EMAIL_FROM_ADDRESS", "EMAIL_FROM_NAME", "SMTP_ADDR", "SMTP_TLS", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_ALLOW_INSECURE", "EMAIL_INVITE_TTL_HOURS",
		"SIGNUP_MODE", "SIGNUP_ALLOWED_DOMAINS",
	} {
		t.Setenv(name, "")
	}

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, AppEnvDevelopment, cfg.AppEnv)
	assert.Equal(t, 8080, cfg.AppPort)
	assert.Equal(t, "vaultly", cfg.JWTIssuer)
	assert.Equal(t, 15*time.Minute, cfg.JWTAccessTTL)
	assert.Equal(t, 7*24*time.Hour, cfg.JWTRefreshTTL)
	assert.Equal(t, 25, cfg.DatabaseMaxOpenConns)
	assert.Equal(t, 5, cfg.DatabaseMaxIdleConns)
	assert.Equal(t, 30, cfg.DatabaseConnMaxLifetime)
	assert.Equal(t, 3, cfg.RedisMaxRetries)
	assert.Equal(t, 10, cfg.RedisPoolSize)
	assert.Equal(t, uint32(19456), cfg.Argon2MemoryKiB)
	assert.Equal(t, uint32(2), cfg.Argon2Iterations)
	assert.Equal(t, uint8(1), cfg.Argon2Parallelism)
	assert.Equal(t, "http://localhost:3000", cfg.AppWebURL)
	assert.Equal(t, MailDriverSMTP, cfg.MailDriver)
	assert.Equal(t, DefaultEmailFromAddress, cfg.EmailFromAddress,
		"the envDefault tag must match DefaultEmailFromAddress (tags can't use constants)")
	assert.Equal(t, "Vaultly", cfg.EmailFromName)
	assert.Equal(t, "localhost:1025", cfg.SMTPAddr)
	assert.Equal(t, 48, cfg.EmailInviteTTLHours)
}

// JWT_ACCESS_TOKEN_TTL_SECONDS is a development-only override (#56): it lets the
// E2E suite drive real access-token expiry in seconds instead of waiting out
// the minutes-granularity production TTL.
func TestLoad_AccessTokenTTLSecondsOverride(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("APP_ENV", AppEnvDevelopment)
	t.Setenv("JWT_ACCESS_TOKEN_TTL_SECONDS", "8")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 8*time.Second, cfg.JWTAccessTTL, "the seconds override wins over the minutes default")
}

// Outside development the override is a startup error rather than silently
// shortening (or ignoring) production token lifetimes.
func TestLoad_AccessTokenTTLSecondsOverride_RejectedOutsideDevelopment(t *testing.T) {
	for _, env := range []string{AppEnvStaging, AppEnvProduction} {
		t.Run(env, func(t *testing.T) {
			for k, v := range baseEnv() {
				t.Setenv(k, v)
			}
			t.Setenv("APP_ENV", env)
			t.Setenv("JWT_ACCESS_TOKEN_TTL_SECONDS", "8")

			_, err := Load()
			assert.ErrorIs(t, err, errAccessTTLSecondsNotDev)
		})
	}
}

// RATE_LIMIT_AUTH_RPM drives the per-IP auth-endpoint limit (ADR-026). It
// defaults to the PRD's 10/min, and a value below 1 is a startup error rather
// than a silently disabled limit.
func TestLoad_RateLimitAuthRPM(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("RATE_LIMIT_AUTH_RPM", "")
	t.Setenv("RATE_LIMIT_USER_RPM", "")
	t.Setenv("RATE_LIMIT_FREE_RPM", "")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 10, cfg.RateLimitAuthRPM)
	assert.Equal(t, DefaultRateLimitUserRPM, cfg.RateLimitUserRPM, "one default for everyone (ADR-056)")
	assert.Empty(t, cfg.Deprecations)

	t.Setenv("RATE_LIMIT_AUTH_RPM", "0")
	_, err = Load()
	require.ErrorIs(t, err, errInvalidRateLimit)

	t.Setenv("RATE_LIMIT_AUTH_RPM", "10")
	t.Setenv("RATE_LIMIT_USER_RPM", "0")
	_, err = Load()
	require.ErrorIs(t, err, errInvalidRateLimit, "an explicit 0 is refused, not taken as unset")

	// The service token budgets too (Slice 8.1).
	t.Setenv("RATE_LIMIT_USER_RPM", "300")
	for _, key := range []string{"RATE_LIMIT_TOKEN_RPM", "RATE_LIMIT_TOKEN_FAIL_RPM"} {
		t.Setenv(key, "0")
		_, err = Load()
		require.ErrorIs(t, err, errInvalidRateLimit, key)
		t.Setenv(key, "100")
	}
	cfg, err = Load()
	require.NoError(t, err)
	assert.Equal(t, 100, cfg.RateLimitTokenFailRPM)
}

// RATE_LIMIT_FREE_RPM, from when there were plans, is still read for one
// release, with a deprecation; RATE_LIMIT_USER_RPM wins when both are set.
func TestLoad_RateLimitUserRPMDeprecatedName(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("RATE_LIMIT_USER_RPM", "")
	t.Setenv("RATE_LIMIT_FREE_RPM", "45")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 45, cfg.RateLimitUserRPM)
	require.Len(t, cfg.Deprecations, 1)
	assert.Contains(t, cfg.Deprecations[0], "RATE_LIMIT_USER_RPM")

	t.Setenv("RATE_LIMIT_USER_RPM", "120")
	cfg, err = Load()
	require.NoError(t, err)
	assert.Equal(t, 120, cfg.RateLimitUserRPM)
	require.Len(t, cfg.Deprecations, 1)
	assert.Contains(t, cfg.Deprecations[0], "ignored")

	t.Setenv("RATE_LIMIT_USER_RPM", "")
	t.Setenv("RATE_LIMIT_FREE_RPM", "0")
	_, err = Load()
	assert.ErrorIs(t, err, errInvalidRateLimit)
}

// The failed-login lockout (ADR-027) defaults to 5 attempts / 15 minutes, and
// a value below 1 is a startup error rather than a disabled lockout.
func TestLoad_LoginLockout(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("LOGIN_MAX_FAILED_ATTEMPTS", "")
	t.Setenv("LOGIN_LOCKOUT_MINUTES", "")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 5, cfg.LoginMaxFailedAttempts)
	assert.Equal(t, 15, cfg.LoginLockoutMinutes)

	t.Setenv("LOGIN_MAX_FAILED_ATTEMPTS", "0")
	_, err = Load()
	assert.ErrorIs(t, err, errInvalidLoginLockout)
}

// The worker settings (ADR-029) default to ENV_VARS.md §3.10. A dropped
// envDefault would zero the concurrency or a queue weight, and a zero-weight
// queue's tasks are never processed.
func TestLoad_WorkerDefaults(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	for _, name := range []string{
		"WORKER_CONCURRENCY", "WORKER_QUEUE_CRITICAL_PRIORITY", "WORKER_QUEUE_DEFAULT_PRIORITY",
		"WORKER_QUEUE_LOW_PRIORITY", "WORKER_TASK_RETENTION_HOURS", "CRON_PURGE_SCHEDULE",
	} {
		t.Setenv(name, "")
	}

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 10, cfg.WorkerConcurrency)
	assert.Equal(t, 5, cfg.WorkerQueueCriticalPriority)
	assert.Equal(t, 1, cfg.WorkerQueueDefaultPriority)
	assert.Equal(t, 1, cfg.WorkerQueueLowPriority)
	assert.Equal(t, 24, cfg.WorkerTaskRetentionHours)
	assert.Equal(t, "0 2 * * *", cfg.CronPurgeSchedule)
	assert.Equal(t, "0 0 * * *", cfg.CronExpiryCheckSchedule)
}

// Google sign-in (Slice 4.6): off unless both client settings are set,
// with the defaults filled in and the callback URL checked.
func TestValidate_GoogleSettings(t *testing.T) {
	const prodCallback = "https://api.vaultly.com" + GoogleCallbackPath
	cases := []struct {
		name   string
		mutate func(*Config)
		want   error
	}{
		{"off", func(*Config) {}, nil},
		{"on with the local defaults", func(c *Config) { c.GoogleClientID, c.GoogleClientSecret = "id", "secret" }, nil},
		{"client id alone", func(c *Config) { c.GoogleClientID = "id" }, errGoogleHalfConfigured},
		{"secret alone", func(c *Config) { c.GoogleClientSecret = "secret" }, errGoogleHalfConfigured},
		{"production over https", func(c *Config) {
			c.AppEnv, c.MailDriver, c.AppWebURL = AppEnvProduction, MailDriverResend, "https://app.vaultly.com"
			c.EmailFromAddress = "no-reply@vaultly.com"
			c.GoogleClientID, c.GoogleClientSecret, c.GoogleRedirectURL = "id", "secret", prodCallback
		}, nil},
		{"production over http", func(c *Config) {
			c.AppEnv, c.MailDriver, c.AppWebURL = AppEnvProduction, MailDriverResend, "https://app.vaultly.com"
			c.EmailFromAddress = "no-reply@vaultly.com"
			c.GoogleClientID, c.GoogleClientSecret, c.GoogleRedirectURL = "id", "secret", "http://api.vaultly.com"+GoogleCallbackPath
		}, errInvalidGoogleRedirect},
		{"another path", func(c *Config) {
			c.GoogleClientID, c.GoogleClientSecret, c.GoogleRedirectURL = "id", "secret", "http://localhost:8080/callback"
		}, errInvalidGoogleRedirect},
		{"a query", func(c *Config) {
			c.GoogleClientID, c.GoogleClientSecret, c.GoogleRedirectURL = "id", "secret", DefaultGoogleRedirectURL+"?x=1"
		}, errInvalidGoogleRedirect},
		{"issuer override outside development", func(c *Config) {
			c.AppEnv, c.MailDriver, c.AppWebURL = AppEnvStaging, MailDriverResend, "https://app.vaultly.com"
			c.EmailFromAddress = "no-reply@vaultly.com"
			c.GoogleIssuerURL = "http://localhost:18090"
		}, errGoogleIssuerNotDev},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(cfg)
			err := validate(cfg)
			if tc.want == nil {
				require.NoError(t, err)
				assert.NotEmpty(t, cfg.GoogleIssuerURL)
				assert.NotEmpty(t, cfg.GoogleRedirectURL)
				return
			}
			require.ErrorIs(t, err, tc.want)
		})
	}
	assert.False(t, validConfig().GoogleEnabled())
}

// GitHub sign-in (Slice 4.7) follows the same rules as Google.
func TestValidate_GitHubSettings(t *testing.T) {
	prod := func(c *Config) {
		c.AppEnv, c.MailDriver, c.AppWebURL = AppEnvProduction, MailDriverResend, "https://app.vaultly.com"
		c.EmailFromAddress = "no-reply@vaultly.com"
	}
	cases := []struct {
		name   string
		mutate func(*Config)
		want   error
	}{
		{"off", func(*Config) {}, nil},
		{"on with the local defaults", func(c *Config) { c.GitHubClientID, c.GitHubClientSecret = "id", "secret" }, nil},
		{"client id alone", func(c *Config) { c.GitHubClientID = "id" }, errGitHubHalfConfigured},
		{"production over https", func(c *Config) {
			prod(c)
			c.GitHubClientID, c.GitHubClientSecret = "id", "secret"
			c.GitHubRedirectURL = "https://api.vaultly.com" + GitHubCallbackPath
		}, nil},
		{"google's callback", func(c *Config) {
			c.GitHubClientID, c.GitHubClientSecret, c.GitHubRedirectURL = "id", "secret", DefaultGoogleRedirectURL
		}, errInvalidGitHubRedirect},
		{"url override outside development", func(c *Config) { prod(c); c.GitHubAPIURL = "http://localhost:18091/api" }, errGitHubURLNotDev},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(cfg)
			err := validate(cfg)
			if tc.want == nil {
				require.NoError(t, err)
				assert.NotEmpty(t, cfg.GitHubURL)
				assert.NotEmpty(t, cfg.GitHubAPIURL)
				return
			}
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestValidate_OIDCSettings(t *testing.T) {
	prod := func(c *Config) {
		c.AppEnv, c.MailDriver, c.AppWebURL = AppEnvProduction, MailDriverResend, "https://app.vaultly.com"
		c.EmailFromAddress = "no-reply@vaultly.com"
	}
	on := func(c *Config) {
		c.OIDCIssuerURL, c.OIDCClientID, c.OIDCClientSecret = "https://sso.example.com/realms/acme", "id", "secret"
		c.OIDCDisplayName = "Acme SSO"
	}
	cases := []struct {
		name   string
		mutate func(*Config)
		want   error
	}{
		{"off", func(*Config) {}, nil},
		{"on with the local callback", on, nil},
		{"the issuer alone", func(c *Config) { c.OIDCIssuerURL = "https://sso.example.com" }, errOIDCHalfConfigured},
		{"no secret", func(c *Config) { on(c); c.OIDCClientSecret = "" }, errOIDCHalfConfigured},
		{"production over https", func(c *Config) {
			prod(c)
			on(c)
			c.OIDCRedirectURL = "https://api.vaultly.com" + OIDCCallbackPath
		}, nil},
		{"an http issuer outside development", func(c *Config) {
			prod(c)
			on(c)
			c.OIDCIssuerURL = "http://sso.example.com"
			c.OIDCRedirectURL = "https://api.vaultly.com" + OIDCCallbackPath
		}, errInvalidOIDCIssuer},
		{"an http issuer in development", func(c *Config) { on(c); c.OIDCIssuerURL = "http://localhost:18090" }, nil},
		{"an issuer with a query", func(c *Config) { on(c); c.OIDCIssuerURL = "https://sso.example.com/?x=1" }, errInvalidOIDCIssuer},
		{"github's callback", func(c *Config) { on(c); c.OIDCRedirectURL = DefaultGitHubRedirectURL }, errInvalidOIDCRedirect},
		{"a blank name", func(c *Config) { on(c); c.OIDCDisplayName = "  " }, errInvalidOIDCName},
		{"a long name", func(c *Config) { on(c); c.OIDCDisplayName = strings.Repeat("x", 41) }, errInvalidOIDCName},
		{"a control character in the name", func(c *Config) { on(c); c.OIDCDisplayName = "Acme\nSSO" }, errInvalidOIDCName},
		{"SSO required without a provider", func(c *Config) { c.SSORequired = true }, errSSONeedsOIDC},
		{"SSO required with one", func(c *Config) { on(c); c.SSORequired = true }, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(cfg)
			err := validate(cfg)
			if tc.want == nil {
				require.NoError(t, err)
				if cfg.OIDCEnabled() {
					assert.NotEmpty(t, cfg.OIDCRedirectURL)
				}
				return
			}
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestParseNetworks(t *testing.T) {
	nets, err := parseNetworks(" 10.1.2.3/8, 192.168.1.20 ,fd00::/8, ::ffff:172.16.0.0/108")
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.20/32"),
		netip.MustParsePrefix("fd00::/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
	}, nets)

	nets, err = parseNetworks("")
	require.NoError(t, err)
	require.Empty(t, nets)

	for _, bad := range []string{"example.com", "10.0.0.0/33", "10.0.0", "fe80::1%eth0", "::ffff:0:0/90"} {
		_, err = parseNetworks(bad)
		require.ErrorIs(t, err, errInvalidWebhookNetworks, bad)
	}
}
