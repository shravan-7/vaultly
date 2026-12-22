package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// Sentinel errors for required/validated config. Load wraps them as
// "config validation failed: <sentinel>", so the user-facing message is
// preserved while callers can still match on the underlying error via errors.Is.
var (
	errMissingDatabaseURL     = errors.New("DATABASE_URL is required")
	errMissingRedisURL        = errors.New("REDIS_URL is required")
	errMissingJWTPrivateKey   = errors.New("JWT_PRIVATE_KEY is required")
	errMissingJWTPublicKey    = errors.New("JWT_PUBLIC_KEY is required")
	errInvalidExportStorage   = errors.New("EXPORT_STORAGE must be local or s3")
	errMissingExportDir       = errors.New("EXPORT_DIR is required with EXPORT_STORAGE=local")
	errIncompleteS3           = errors.New("EXPORT_STORAGE=s3 needs AWS_S3_BUCKET, AWS_REGION, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY")
	errInvalidS3Endpoint      = errors.New("AWS_S3_ENDPOINT must be an http(s) URL (https outside development)")
	errInvalidTrashRetention  = errors.New("TRASH_RETENTION_DAYS must be between 1 and 3650")
	errMissingVaultMasterKey  = errors.New("VAULT_MASTER_KEY (or VAULT_MASTER_KEYS) is required")
	errInvalidMasterKeyRing   = errors.New("invalid master key settings")
	errInvalidVaultMasterKey  = errors.New("VAULT_MASTER_KEY must be 32 bytes hex-encoded (64 hex characters; generate with: openssl rand -hex 32)")
	errMissingCORSOrigins     = errors.New("APP_CORS_ORIGINS is required")
	errInvalidAppEnv          = errors.New("APP_ENV must be one of: development, staging, production")
	errInvalidRateLimit       = errors.New("RATE_LIMIT_AUTH_RPM, RATE_LIMIT_USER_RPM, RATE_LIMIT_TOKEN_RPM, RATE_LIMIT_TOKEN_FAIL_RPM and RATE_LIMIT_WS_CONNECTIONS must be at least 1")
	errInvalidLoginLockout    = errors.New("LOGIN_MAX_FAILED_ATTEMPTS and LOGIN_LOCKOUT_MINUTES must be at least 1")
	errAccessTTLSecondsNotDev = errors.New("JWT_ACCESS_TOKEN_TTL_SECONDS is a development-only override (APP_ENV=development)")
	errInvalidArgon2Params    = errors.New("ARGON2_* params out of range: memory 1–1048576 KiB, iterations 1–10, parallelism 1–16")
	errInvalidWebURL          = errors.New("APP_WEB_URL must be an absolute http(s) URL with no path, e.g. http://localhost:3000 (https outside development)")
	errInvalidMailDriver      = errors.New("MAIL_DRIVER must be one of: resend, smtp")
	errInvalidSMTPTLS         = errors.New("SMTP_TLS must be one of: starttls, tls, none")
	errSMTPInsecure           = errors.New("SMTP_TLS=none sends email, including sign-in codes, unencrypted: outside development it needs SMTP_ALLOW_INSECURE=true")
	errSMTPAuthHalfSet        = errors.New("SMTP_USERNAME and SMTP_PASSWORD must be set together")
	errSMTPAuthPlaintext      = errors.New("SMTP credentials are only sent over TLS: with SMTP_USERNAME set, SMTP_TLS must be starttls or tls (unless SMTP_ADDR is localhost)")
	errInvalidSMTPAddr        = errors.New("SMTP_ADDR must be host:port")
	errInvalidSignupMode      = errors.New("SIGNUP_MODE must be one of: open, invite, closed")
	errInvalidSignupDomain    = errors.New("SIGNUP_ALLOWED_DOMAINS must be a comma-separated list of domains, e.g. example.com,example.org")
	errInvalidAuditRetention  = errors.New("AUDIT_RETENTION_DAYS must be 0 (keep forever) or between 30 and 36500")
	errInvalidAuditStreamURL  = errors.New("AUDIT_STREAM_URL must be https://host/path, http://host/path or syslog+tls://host:6514")
	errAuditCAWithoutURL      = errors.New("AUDIT_STREAM_CA_FILE is set but AUDIT_STREAM_URL isn't")
	errInvalidAuditHeader     = errors.New("AUDIT_STREAM_HEADER must be one header but Host, e.g. \"Authorization: Splunk <token>\", and works only with an http(s) AUDIT_STREAM_URL")
	errInvalidMetricsAddr     = errors.New("API_METRICS_ADDR and WORKER_METRICS_ADDR must be host:port or :port, e.g. 127.0.0.1:9464")
	errInvalidWebhookNetworks = errors.New("WEBHOOK_ALLOWED_NETWORKS must be a comma-separated list of networks or addresses, e.g. 10.0.0.0/8,192.168.1.20")
	errMissingEmailFrom       = errors.New("EMAIL_FROM_ADDRESS must be a plain email address, with no display name (use EMAIL_FROM_NAME)")
	errInvalidInviteTTL       = errors.New("EMAIL_INVITE_TTL_HOURS must be between 1 and 720")
	errDefaultEmailFrom       = errors.New("EMAIL_FROM_ADDRESS must be set to a real sender address outside development (with Resend, one verified in your account)")
	errGoogleHalfConfigured   = errors.New("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET must be set together")
	errInvalidGoogleRedirect  = errors.New("GOOGLE_REDIRECT_URL must be an absolute http(s) URL ending in /api/v1/auth/oauth/google/callback (https outside development)")
	errGoogleIssuerNotDev     = errors.New("GOOGLE_ISSUER_URL is a development-only override (APP_ENV=development)")
	errGitHubHalfConfigured   = errors.New("GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET must be set together")
	errInvalidGitHubRedirect  = errors.New("GITHUB_REDIRECT_URL must be an absolute http(s) URL ending in /api/v1/auth/oauth/github/callback (https outside development)")
	errGitHubURLNotDev        = errors.New("GITHUB_URL and GITHUB_API_URL are development-only overrides (APP_ENV=development)")
	errOIDCHalfConfigured     = errors.New("OIDC_ISSUER_URL, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET must be set together")
	errInvalidOIDCIssuer      = errors.New("OIDC_ISSUER_URL must be an absolute https URL with no query or fragment, e.g. https://sso.example.com/realms/acme (http only in development)")
	errInvalidOIDCRedirect    = errors.New("OIDC_REDIRECT_URL must be an absolute http(s) URL ending in /api/v1/auth/oauth/oidc/callback (https outside development)")
	errInvalidOIDCName        = errors.New("OIDC_DISPLAY_NAME must be 1-40 printable characters")
	errSSONeedsOIDC           = errors.New("SSO_REQUIRED=true needs OpenID Connect sign-in set up (OIDC_ISSUER_URL, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET)")
)

// Mail drivers (ADR-040, ADR-056): Resend, or any SMTP server (Mailpit in
// local development).
const (
	MailDriverResend = "resend"
	MailDriverSMTP   = "smtp"
)

// SMTP transport security (SMTP_TLS).
const (
	SMTPTLSStartTLS = "starttls" // upgrade a plain connection; refuse a server that can't
	SMTPTLSImplicit = "tls"      // TLS from the first byte (usually port 465)
	SMTPTLSNone     = "none"     // plaintext: development, or SMTP_ALLOW_INSECURE
)

// Signup modes (SIGNUP_MODE, ADR-056): who may create an account.
const (
	SignupOpen   = "open"   // anyone
	SignupInvite = "invite" // only an email with a pending workspace invitation
	SignupClosed = "closed" // nobody (except the first account on an empty instance)
)

// DefaultEmailFromAddress is EMAIL_FROM_ADDRESS's local-development default.
// Resend would refuse it, so it's rejected with MAIL_DRIVER=resend.
const DefaultEmailFromAddress = "no-reply@vaultly.localhost"

// Canonical APP_ENV values. Defined here in the config layer rather than reused
// from the sqlc-generated database AppEnvType: that type maps a DB enum column
// and importing it would make config reach into the persistence layer. Callers
// comparing cfg.AppEnv should use these constants instead of literal strings.
const (
	AppEnvDevelopment = "development"
	AppEnvStaging     = "staging"
	AppEnvProduction  = "production"
)

// validAppEnvs is the accepted set of APP_ENV values; validation is one map
// lookup rather than a chain of string comparisons.
var validAppEnvs = map[string]struct{}{
	AppEnvDevelopment: {},
	AppEnvStaging:     {},
	AppEnvProduction:  {},
}

// Config holds all configuration for the application.
// Variables are loaded from environment variables using caarlos0/env.
//
// Presence/required checks for every field are intentionally NOT expressed via
// the `,required` env-tag option. Keeping them all in validate() instead means
// there is exactly one place that decides what's required and which sentinel
// error it returns — callers matching via errors.Is (and the tests in
// config_test.go) don't need to care whether a given field was rejected at
// parse time or at validation time.
type Config struct {
	// Server
	AppEnv  string `env:"APP_ENV" envDefault:"development"`
	AppPort int    `env:"APP_PORT" envDefault:"8080"`

	// TrustedProxies is the list of IPs/CIDRs allowed to set X-Forwarded-For,
	// which the realip middleware honors. Default is loopback-only; set TRUSTED_PROXIES
	// to your reverse proxy's address when deployed behind one. Populated
	// manually in Load (see parseTrustedProxies) rather than via an env tag,
	// since TRUSTED_PROXIES needs whitespace-trimming and blank-collapsing that
	// the env library's built-in envSeparator splitting doesn't do.
	TrustedProxies []string

	// CORSAllowedOrigins is the list of origins the CORS middleware permits
	// (Access-Control-Allow-Origin). Required — credentials mode is on, so the
	// allowlist is security-critical and has no implicit default; set
	// APP_CORS_ORIGINS explicitly (e.g. the web app origin(s)). Populated
	// manually in Load for the same reason as TrustedProxies.
	CORSAllowedOrigins []string

	// AppWebURL is the web app's origin. Links in emails open pages there
	// (ADR-040).
	AppWebURL string `env:"APP_WEB_URL" envDefault:"http://localhost:3000"`

	// Sign in with Google (Slice 4.6, ADR-053). On when both the client id
	// and secret are set; the web app hides its Google buttons otherwise.
	// GoogleRedirectURL is the API's callback as registered with Google.
	// GoogleIssuerURL is Google's; tests and the E2E suite point it at a
	// fake provider (development only).
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET"`
	GoogleRedirectURL  string `env:"GOOGLE_REDIRECT_URL"`
	GoogleIssuerURL    string `env:"GOOGLE_ISSUER_URL"`

	// Sign in with GitHub (Slice 4.7, ADR-054): an OAuth app, on when both
	// the client id and secret are set. GitHubURL and GitHubAPIURL are
	// GitHub's; tests and the E2E suite point them at a fake (development
	// only).
	GitHubClientID     string `env:"GITHUB_CLIENT_ID"`
	GitHubClientSecret string `env:"GITHUB_CLIENT_SECRET"`
	GitHubRedirectURL  string `env:"GITHUB_REDIRECT_URL"`
	GitHubURL          string `env:"GITHUB_URL"`
	GitHubAPIURL       string `env:"GITHUB_API_URL"`

	// Sign in with any OpenID Connect provider (Slice 9.4, ADR-072): on
	// when the issuer, client id and secret are set. OIDCDisplayName names
	// it on the buttons ("Continue with Acme SSO"). OIDCTrustEmail accepts
	// an email the provider doesn't mark verified at all (no
	// email_verified claim, as with Entra ID); one it marks unverified is
	// refused regardless. SSORequired makes new accounts come through it,
	// and an account linked to it sign in only through it; instance admins
	// keep their password.
	OIDCIssuerURL    string `env:"OIDC_ISSUER_URL"`
	OIDCClientID     string `env:"OIDC_CLIENT_ID"`
	OIDCClientSecret string `env:"OIDC_CLIENT_SECRET"`
	OIDCDisplayName  string `env:"OIDC_DISPLAY_NAME" envDefault:"single sign-on"`
	OIDCRedirectURL  string `env:"OIDC_REDIRECT_URL"`
	OIDCTrustEmail   bool   `env:"OIDC_TRUST_EMAIL" envDefault:"false"`
	SSORequired      bool   `env:"SSO_REQUIRED" envDefault:"false"`

	// Email (ADR-040). The API only queues emails; the worker sends them with
	// MailDriver. RESEND_API_KEY is checked when the worker builds its sender,
	// so the API never needs it.
	MailDriver       string `env:"MAIL_DRIVER" envDefault:"smtp"`
	ResendAPIKey     string `env:"RESEND_API_KEY"`
	EmailFromAddress string `env:"EMAIL_FROM_ADDRESS" envDefault:"no-reply@vaultly.localhost"` // DefaultEmailFromAddress
	EmailFromName    string `env:"EMAIL_FROM_NAME" envDefault:"Vaultly"`
	SMTPAddr         string `env:"SMTP_ADDR" envDefault:"localhost:1025"`
	// SMTPTLS is starttls, tls or none. Unset: none in development (Mailpit),
	// starttls elsewhere. Resolved in Load.
	SMTPTLS           string `env:"SMTP_TLS"`
	SMTPUsername      string `env:"SMTP_USERNAME"`
	SMTPPassword      string `env:"SMTP_PASSWORD"`
	SMTPAllowInsecure bool   `env:"SMTP_ALLOW_INSECURE" envDefault:"false"`

	// Signup control (ADR-056). SignupAllowedDomains is parsed in Load from
	// the comma-separated SIGNUP_ALLOWED_DOMAINS (lower-cased; empty = any).
	SignupMode           string   `env:"SIGNUP_MODE" envDefault:"open"`
	SignupAllowedDomains []string `env:"-"`

	// ShareLinksEnabled lets people share a secret by link with someone who
	// has no account. False: no new links, and existing ones don't open.
	ShareLinksEnabled bool `env:"SHARE_LINKS_ENABLED" envDefault:"true"`

	// EmailInviteTTLHours is how long a workspace invite link stays valid
	// (Slice 2.5).
	EmailInviteTTLHours int `env:"EMAIL_INVITE_TTL_HOURS" envDefault:"48"`

	// Database
	DatabaseURL             string `env:"DATABASE_URL"`
	DatabaseMaxOpenConns    int    `env:"DATABASE_MAX_OPEN_CONNS" envDefault:"25"`
	DatabaseMaxIdleConns    int    `env:"DATABASE_MAX_IDLE_CONNS" envDefault:"5"`
	DatabaseConnMaxLifetime int    `env:"DATABASE_CONN_MAX_LIFETIME_MINUTES" envDefault:"30"`

	// Redis
	RedisURL        string `env:"REDIS_URL"`
	RedisMaxRetries int    `env:"REDIS_MAX_RETRIES" envDefault:"3"`
	RedisPoolSize   int    `env:"REDIS_POOL_SIZE" envDefault:"10"`

	// RateLimitAuthRPM is the per-client-IP request budget per minute across
	// the unauthenticated auth endpoints (login, register, password reset,
	// email verification). Counted in Redis (ADR-026, PRD §17).
	RateLimitAuthRPM int `env:"RATE_LIMIT_AUTH_RPM" envDefault:"10"`

	// RateLimitUserRPM is each user's request budget per minute across the
	// authenticated endpoints (PRD §17, ADR-028). The same for everyone: there
	// are no plans (ADR-056). Resolved in Load from RATE_LIMIT_USER_RPM, else
	// the deprecated RATE_LIMIT_FREE_RPM, else DefaultRateLimitUserRPM.
	RateLimitUserRPM int `env:"-"`

	// The raw rate limit variables, nil when unset, so an explicit 0 is still
	// refused rather than taken as "not set". Read RateLimitUserRPM instead.
	RateLimitUserRPMEnv    *int `env:"RATE_LIMIT_USER_RPM"`
	LegacyRateLimitFreeRPM *int `env:"RATE_LIMIT_FREE_RPM"`

	// RateLimitTokenRPM is each service account token's request budget per
	// minute, apart from people's (Slice 8.1, ADR-065): a CI job reading a
	// dozen secrets shouldn't share a budget with anyone.
	RateLimitTokenRPM int `env:"RATE_LIMIT_TOKEN_RPM" envDefault:"600"`

	// RateLimitTokenFailRPM is each client IP's budget of refused service
	// tokens per minute (bad, revoked or expired). Over it, every token from
	// the IP is refused before any lookup until the minute ends. Higher than
	// RATE_LIMIT_AUTH_RPM: a lookup is cheap next to a password check, and a
	// job retrying a rotated token shouldn't lock its neighbors out.
	RateLimitTokenFailRPM int `env:"RATE_LIMIT_TOKEN_FAIL_RPM" envDefault:"120"`

	// RateLimitStreams is how many live-update streams each user may have
	// open at once, across API instances (Slice 10.5): one per visible tab.
	RateLimitStreams int `env:"RATE_LIMIT_WS_CONNECTIONS" envDefault:"10"`

	// Deprecations lists the deprecated settings in use, one message each,
	// for the binaries to log at startup.
	Deprecations []string `env:"-"`

	// Failed-login lockout (ADR-027): after LoginMaxFailedAttempts failed
	// sign-ins for one email, that email is locked for LoginLockoutMinutes
	// from the last failure. Defaults match the PRD's OTP policy (5 / 15).
	LoginMaxFailedAttempts int `env:"LOGIN_MAX_FAILED_ATTEMPTS" envDefault:"5"`
	LoginLockoutMinutes    int `env:"LOGIN_LOCKOUT_MINUTES" envDefault:"15"`

	// JWT
	JWTPrivateKey            string `env:"JWT_PRIVATE_KEY"`
	JWTPublicKey             string `env:"JWT_PUBLIC_KEY"`
	JWTAccessTokenTTLMinutes int    `env:"JWT_ACCESS_TOKEN_TTL_MINUTES" envDefault:"15"`
	// JWTAccessTokenTTLSeconds, when > 0, overrides the minutes TTL. It exists
	// only so the E2E suite can drive real access-token expiry in seconds
	// (#56). It is rejected outside development, so production lifetimes can
	// never be shortened (or silently ignored) by a stray env var.
	JWTAccessTokenTTLSeconds int    `env:"JWT_ACCESS_TOKEN_TTL_SECONDS"`
	JWTRefreshTokenTTLDays   int    `env:"JWT_REFRESH_TOKEN_TTL_DAYS" envDefault:"7"`
	JWTIssuer                string `env:"JWT_ISSUER" envDefault:"vaultly"`
	JWTAccessTTL             time.Duration
	JWTRefreshTTL            time.Duration

	// Encryption. VAULT_MASTER_KEY is key 1; VAULT_MASTER_KEYS ("id:hex,...")
	// holds more, and VAULT_MASTER_KEY_ID picks the one that seals (Slice
	// 6.4, ADR-058). MasterKeyRing builds the ring; validate checks it.
	VaultMasterKey   string `env:"VAULT_MASTER_KEY"`
	VaultMasterKeys  string `env:"VAULT_MASTER_KEYS"`
	VaultMasterKeyID int    `env:"VAULT_MASTER_KEY_ID"`

	// Worker (asynq; ENV_VARS.md §3.10, ADR-029). Queue weights are relative:
	// critical tasks are picked 5x as often as default or low ones by default.
	WorkerConcurrency           int    `env:"WORKER_CONCURRENCY" envDefault:"10"`
	WorkerQueueCriticalPriority int    `env:"WORKER_QUEUE_CRITICAL_PRIORITY" envDefault:"5"`
	WorkerQueueDefaultPriority  int    `env:"WORKER_QUEUE_DEFAULT_PRIORITY" envDefault:"1"`
	WorkerQueueLowPriority      int    `env:"WORKER_QUEUE_LOW_PRIORITY" envDefault:"1"`
	WorkerTaskRetentionHours    int    `env:"WORKER_TASK_RETENTION_HOURS" envDefault:"24"`
	CronPurgeSchedule           string `env:"CRON_PURGE_SCHEDULE" envDefault:"0 2 * * *"`
	CronExpiryCheckSchedule     string `env:"CRON_EXPIRY_CHECK_SCHEDULE" envDefault:"0 0 * * *"`
	CronVaultAccessSchedule     string `env:"CRON_VAULT_ACCESS_SCHEDULE" envDefault:"* * * * *"`
	// WorkerHealthAddr is where the worker answers GET /healthz: 200 when it
	// reaches Postgres and Redis, 503 otherwise (Slice 6.3). Loopback by
	// default; the Compose health check probes it from inside the container.
	WorkerHealthAddr string `env:"WORKER_HEALTH_ADDR" envDefault:"127.0.0.1:8081"`
	// APIMetricsAddr and WorkerMetricsAddr are where each answers GET
	// /metrics (Slice 11.1, ADR-078); empty answers nowhere. Nobody signs in
	// to read them, so never an address the internet reaches.
	APIMetricsAddr    string `env:"API_METRICS_ADDR"`
	WorkerMetricsAddr string `env:"WORKER_METRICS_ADDR"`
	// TrashRetentionDays is how long a secret stays in the trash before the
	// nightly purge (CRON_PURGE_SCHEDULE) deletes it for good (Slice 6.5).
	TrashRetentionDays int `env:"TRASH_RETENTION_DAYS" envDefault:"30"`

	// AuditRetentionDays is how long audit entries are kept; 0, the default,
	// is forever (Slice 10.4, ADR-076).
	AuditRetentionDays int `env:"AUDIT_RETENTION_DAYS" envDefault:"0"`
	// AuditStreamURL is where the worker sends every audit entry, as JSON
	// lines over HTTP or syslog over TLS; empty sends none. The header may
	// hold the collector's token. The CA file is for a private CA.
	AuditStreamURL    string `env:"AUDIT_STREAM_URL"`
	AuditStreamHeader string `env:"AUDIT_STREAM_HEADER"`
	AuditStreamCAFile string `env:"AUDIT_STREAM_CA_FILE"`

	// WebhookAllowedNetworks (WEBHOOK_ALLOWED_NETWORKS) are the private
	// networks webhooks may reach, over http too (Slice 10.2, ADR-074).
	// Empty: only the public internet, over https.
	WebhookAllowedNetworks []netip.Prefix `env:"-"`

	// Vault exports (Slice 6.6, ADR-060): files are kept in EXPORT_DIR (a
	// volume the API and worker share) or an S3-compatible bucket.
	ExportStorage string `env:"EXPORT_STORAGE" envDefault:"local"`
	ExportDir     string `env:"EXPORT_DIR" envDefault:"./data/exports"`
	S3Bucket      string `env:"AWS_S3_BUCKET"`
	S3Region      string `env:"AWS_REGION"`
	S3AccessKeyID string `env:"AWS_ACCESS_KEY_ID"`
	S3SecretKey   string `env:"AWS_SECRET_ACCESS_KEY"`
	// S3Endpoint is a non-AWS service's URL (MinIO, R2, B2...); empty for AWS.
	S3Endpoint     string `env:"AWS_S3_ENDPOINT"`
	S3UsePathStyle bool   `env:"AWS_S3_FORCE_PATH_STYLE" envDefault:"false"`

	// Password hashing (Argon2id) — see ADR-018. SaltLength and KeyLength are
	// fixed (not tunable); only the cost parameters are exposed. They are
	// unsigned on purpose: these are non-negative sizes/counts, and matching
	// argon2's uint32/uint8 parameter types avoids narrowing conversions (and
	// the gosec G115 nolints they'd require) at the wiring boundary. The env
	// library decodes env strings straight into these unsigned fields.
	Argon2MemoryKiB   uint32 `env:"ARGON2_MEMORY_KIB" envDefault:"19456"` // 19 MiB (OWASP)
	Argon2Iterations  uint32 `env:"ARGON2_ITERATIONS" envDefault:"2"`
	Argon2Parallelism uint8  `env:"ARGON2_PARALLELISM" envDefault:"1"`
}

// IsProduction reports whether the app is running with APP_ENV=production. The
// single named predicate for the production environment — callers (e.g.
// logger.ShouldColor) use it instead of repeating the string compare, so
// "production" has one definition.
func (c *Config) IsProduction() bool {
	return c.AppEnv == AppEnvProduction
}

// Load reads environment variables and returns a Config struct.
// It looks for a .env file in the current directory but does not fail if missing.
func Load() (*Config, error) {
	// Load .env file if present (silently ignore if missing)
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to load .env file: %w", err)
	}

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// TrustedProxies and CORSAllowedOrigins are comma-separated env values;
	// read directly from the environment and parsed explicitly before
	// validate() — CORSAllowedOrigins is required, and the check needs the
	// parsed slice. TrustedProxies defaults to loopback-only when unset.
	cfg.TrustedProxies = parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	cfg.CORSAllowedOrigins = parseCORSAllowedOrigins(os.Getenv("APP_CORS_ORIGINS"))
	domains, err := parseSignupDomains(os.Getenv("SIGNUP_ALLOWED_DOMAINS"))
	if err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}
	cfg.SignupAllowedDomains = domains
	if cfg.WebhookAllowedNetworks, err = parseNetworks(os.Getenv("WEBHOOK_ALLOWED_NETWORKS")); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}
	if cfg.SMTPTLS == "" {
		cfg.SMTPTLS = SMTPTLSStartTLS
		if cfg.AppEnv == AppEnvDevelopment {
			cfg.SMTPTLS = SMTPTLSNone
		}
	}

	resolveDeprecated(&cfg)

	// Validate required fields
	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	// Convert duration fields. The seconds override (development only, enforced
	// in validate) takes precedence over the minutes TTL.
	cfg.JWTAccessTTL = time.Duration(cfg.JWTAccessTokenTTLMinutes) * time.Minute
	if cfg.JWTAccessTokenTTLSeconds > 0 {
		cfg.JWTAccessTTL = time.Duration(cfg.JWTAccessTokenTTLSeconds) * time.Second
	}
	cfg.JWTRefreshTTL = time.Duration(cfg.JWTRefreshTokenTTLDays) * 24 * time.Hour

	return &cfg, nil
}

// DefaultTrustedProxies is the loopback-only default: only a proxy on the local
// machine is trusted to set X-Forwarded-For. Override with TRUSTED_PROXIES (a
// comma-separated list of IPs/CIDRs) when deployed behind a known reverse proxy
// — e.g. an AWS ALB's range, or Cloudflare's IPs. See ADR-020.
//
// Exported so the realip middleware references the same single source of truth
// for its empty-input fallback, instead of keeping a second copy that can drift.
var DefaultTrustedProxies = []string{"127.0.0.0/8", "::1/128"}

// splitCSV splits a comma-separated env value into trimmed, non-empty entries.
// An empty/unset value (or only blanks) yields def.
func splitCSV(raw string, def []string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

// parseTrustedProxies splits TRUSTED_PROXIES into IPs/CIDRs, defaulting to the
// loopback-only set. Individual entries are validated by
// middleware.ParseTrustedProxies at startup.
func parseTrustedProxies(raw string) []string {
	return splitCSV(raw, DefaultTrustedProxies)
}

// parseCORSAllowedOrigins splits APP_CORS_ORIGINS into origins. Unlike
// parseTrustedProxies it has no default: the allowlist is required (validated in
// validate()) because credentials mode is on, so an implicit localhost fallback
// would mask a misconfigured deployment.
func parseCORSAllowedOrigins(raw string) []string {
	return splitCSV(raw, nil)
}

// parseSignupDomains reads SIGNUP_ALLOWED_DOMAINS: a comma-separated list of
// bare domains (no @, no scheme), lower-cased. Empty means any domain.
func parseSignupDomains(raw string) ([]string, error) {
	var out []string
	for _, d := range splitCSV(raw, nil) {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if strings.ContainsAny(d, "@/: ") || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") {
			return nil, errInvalidSignupDomain
		}
		out = append(out, d)
	}
	return out, nil
}

// parseNetworks reads WEBHOOK_ALLOWED_NETWORKS: comma-separated CIDR ranges
// or single addresses.
func parseNetworks(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, v := range splitCSV(raw, nil) {
		n, err := netip.ParsePrefix(v)
		if err != nil {
			addr, addrErr := netip.ParseAddr(v)
			if addrErr != nil || addr.Zone() != "" {
				return nil, errInvalidWebhookNetworks
			}
			n = netip.PrefixFrom(addr, addr.BitLen())
		}
		// ::ffff:10.0.0.0/104 is 10.0.0.0/8, which is how it's compared.
		if n.Addr().Is4In6() {
			if n.Bits() < 96 {
				return nil, errInvalidWebhookNetworks
			}
			n = netip.PrefixFrom(n.Addr().Unmap(), n.Bits()-96)
		}
		out = append(out, n.Masked())
	}
	return out, nil
}

func validate(cfg *Config) error {
	// Required fields
	if cfg.DatabaseURL == "" {
		return errMissingDatabaseURL
	}
	if cfg.RedisURL == "" {
		return errMissingRedisURL
	}
	if cfg.JWTPrivateKey == "" {
		return errMissingJWTPrivateKey
	}
	if cfg.JWTPublicKey == "" {
		return errMissingJWTPublicKey
	}
	if err := validateMasterKeys(cfg); err != nil {
		return err
	}
	if len(cfg.CORSAllowedOrigins) == 0 {
		return errMissingCORSOrigins
	}

	// Formats and ranges. Argon2id password-hash parameters are bounded so a
	// misconfigured env fails fast at startup with a clear error instead of a
	// confusing argon2 failure (or silent fallback to defaults). OWASP
	// defaults are within range.
	for _, check := range []func(*Config) error{validateAppEnv, validateAbuseLimits, validateTrashRetention, validateMetrics, validateAudit, validateExportStorage, validateMail, validateSMTP, validateSignup, validateArgon2Params, validateGoogle, validateGitHub, validateOIDC} {
		if err := check(cfg); err != nil {
			return err
		}
	}
	return nil
}

// validateMetrics checks the metrics addresses, if set.
func validateMetrics(cfg *Config) error {
	for _, addr := range []string{cfg.APIMetricsAddr, cfg.WorkerMetricsAddr} {
		if addr == "" {
			continue
		}
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			return errInvalidMetricsAddr
		}
		if _, err = strconv.ParseUint(port, 10, 16); err != nil {
			return errInvalidMetricsAddr
		}
	}
	return nil
}

// Export storage drivers.
const (
	ExportStorageLocal = "local"
	ExportStorageS3    = "s3"
)

// validateExportStorage checks EXPORT_STORAGE and what its driver needs.
func validateExportStorage(cfg *Config) error {
	switch cfg.ExportStorage {
	case ExportStorageLocal:
		if strings.TrimSpace(cfg.ExportDir) == "" {
			return errMissingExportDir
		}
	case ExportStorageS3:
		if cfg.S3Bucket == "" || cfg.S3Region == "" || cfg.S3AccessKeyID == "" || cfg.S3SecretKey == "" {
			return errIncompleteS3
		}
		if cfg.S3Endpoint != "" && !validWebOrigin(cfg.S3Endpoint, cfg.AppEnv == AppEnvDevelopment) {
			return errInvalidS3Endpoint
		}
	default:
		return errInvalidExportStorage
	}
	return nil
}

// validateTrashRetention bounds TRASH_RETENTION_DAYS: at least a day (the
// purge function refuses less), at most ten years.
func validateTrashRetention(cfg *Config) error {
	if cfg.TrashRetentionDays < 1 || cfg.TrashRetentionDays > 3650 {
		return errInvalidTrashRetention
	}
	return nil
}

const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

// SchemeSyslogTLS is AUDIT_STREAM_URL's scheme for syslog over TLS.
const SchemeSyslogTLS = "syslog+tls"

// validateAudit bounds AUDIT_RETENTION_DAYS (the purge function refuses
// under 30 days) and checks where the audit log is streamed to. The errors
// never echo the URL or the header, which may hold a token.
func validateAudit(cfg *Config) error {
	if d := cfg.AuditRetentionDays; d != 0 && (d < 30 || d > 36500) {
		return errInvalidAuditRetention
	}
	overHTTP := false
	if cfg.AuditStreamURL != "" {
		u, err := url.Parse(cfg.AuditStreamURL)
		if err != nil || !validAuditStreamURL(u) {
			return errInvalidAuditStreamURL
		}
		overHTTP = u.Scheme != SchemeSyslogTLS
	} else if cfg.AuditStreamCAFile != "" {
		return errAuditCAWithoutURL
	}
	if cfg.AuditStreamHeader != "" {
		if _, _, ok := cfg.AuditStreamHeaderPair(); !ok || !overHTTP {
			return errInvalidAuditHeader
		}
	}
	return nil
}

// validAuditStreamURL: any http(s) URL, or only a host and port for syslog.
func validAuditStreamURL(u *url.URL) bool {
	if u.Hostname() == "" {
		return false
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err != nil || n == 0 {
			return false
		}
	}
	if u.Scheme == SchemeSyslogTLS {
		return strings.Trim(u.Path, "/") == "" && u.RawQuery == "" && u.User == nil
	}
	return u.Scheme == schemeHTTPS || u.Scheme == schemeHTTP
}

// What RFC 9110 allows in a header, without the exotic: a token, and
// printable ASCII.
var (
	headerName  = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`)
	headerValue = regexp.MustCompile(`^[\x20-\x7e]+$`)
)

// AuditStreamHeaderPair splits AUDIT_STREAM_HEADER into its name and value.
func (c *Config) AuditStreamHeaderPair() (name, value string, ok bool) {
	name, value, ok = strings.Cut(c.AuditStreamHeader, ":")
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	return name, value, ok && headerName.MatchString(name) && !strings.EqualFold(name, "Host") && headerValue.MatchString(value)
}

// validateMasterKeys checks the master key settings. SECURITY.md §2.2: a
// malformed key is a startup error, never a fallback. The errors name the
// setting and never echo a key.
func validateMasterKeys(cfg *Config) error {
	if cfg.VaultMasterKey == "" && strings.TrimSpace(cfg.VaultMasterKeys) == "" {
		return errMissingVaultMasterKey
	}
	if cfg.VaultMasterKey != "" {
		if _, err := crypto.ParseKey(cfg.VaultMasterKey); err != nil {
			return errInvalidVaultMasterKey
		}
	}
	if _, err := cfg.MasterKeyRing(); err != nil {
		return fmt.Errorf("%w: %w", errInvalidMasterKeyRing, err)
	}
	return nil
}

// MasterKeyRing builds the master key ring from VAULT_MASTER_KEY,
// VAULT_MASTER_KEYS and VAULT_MASTER_KEY_ID.
func (c *Config) MasterKeyRing() (*crypto.KeyRing, error) {
	ring, err := crypto.ParseKeyRing(c.VaultMasterKey, c.VaultMasterKeys, c.VaultMasterKeyID)
	if err != nil {
		return nil, fmt.Errorf("master keys: %w", err)
	}
	return ring, nil
}

// DefaultRateLimitUserRPM is the per-user limit when neither
// RATE_LIMIT_USER_RPM nor the deprecated RATE_LIMIT_FREE_RPM is set.
const DefaultRateLimitUserRPM = 300

// resolveDeprecated maps deprecated settings onto their replacements and
// records each one in use. A replacement that's set always wins.
//   - RATE_LIMIT_FREE_RPM (plans are gone, ADR-056) → RATE_LIMIT_USER_RPM.
//     Still read for one release.
func resolveDeprecated(cfg *Config) {
	switch {
	case cfg.RateLimitUserRPMEnv != nil:
		cfg.RateLimitUserRPM = *cfg.RateLimitUserRPMEnv
		if cfg.LegacyRateLimitFreeRPM != nil {
			cfg.Deprecations = append(cfg.Deprecations,
				"RATE_LIMIT_FREE_RPM is deprecated and ignored because RATE_LIMIT_USER_RPM is set; remove it")
		}
	case cfg.LegacyRateLimitFreeRPM != nil:
		cfg.RateLimitUserRPM = *cfg.LegacyRateLimitFreeRPM
		cfg.Deprecations = append(cfg.Deprecations,
			"RATE_LIMIT_FREE_RPM is deprecated: rename it to RATE_LIMIT_USER_RPM; it will stop being read in the next release")
	default:
		cfg.RateLimitUserRPM = DefaultRateLimitUserRPM
	}
}

// validateAppEnv checks APP_ENV and the development-only overrides that
// depend on it.
func validateAppEnv(cfg *Config) error {
	if _, ok := validAppEnvs[cfg.AppEnv]; !ok {
		return errInvalidAppEnv
	}
	if cfg.JWTAccessTokenTTLSeconds != 0 && cfg.AppEnv != AppEnvDevelopment {
		return errAccessTTLSecondsNotDev
	}
	return nil
}

// validateAbuseLimits rejects a rate limit or lockout below 1: a zero would
// silently disable the control rather than configure it (ADR-026, ADR-027).
func validateAbuseLimits(cfg *Config) error {
	if cfg.RateLimitAuthRPM < 1 || cfg.RateLimitUserRPM < 1 || cfg.RateLimitTokenRPM < 1 || cfg.RateLimitTokenFailRPM < 1 || cfg.RateLimitStreams < 1 {
		return errInvalidRateLimit
	}
	if cfg.LoginMaxFailedAttempts < 1 || cfg.LoginLockoutMinutes < 1 {
		return errInvalidLoginLockout
	}
	if cfg.EmailInviteTTLHours < 1 || cfg.EmailInviteTTLHours > 24*30 {
		return errInvalidInviteTTL
	}
	return nil
}

// validateMail checks the email settings: links need a real web origin
// (https outside development), and production can't fall back to SMTP.
func validateMail(cfg *Config) error {
	if !validWebOrigin(cfg.AppWebURL, cfg.AppEnv == AppEnvDevelopment) {
		return errInvalidWebURL
	}
	switch cfg.MailDriver {
	case MailDriverResend, MailDriverSMTP:
	default:
		return errInvalidMailDriver
	}
	addr, err := mail.ParseAddress(cfg.EmailFromAddress)
	if err != nil || addr.Name != "" {
		return errMissingEmailFrom
	}
	// The development default would bounce or be refused anywhere real.
	if addr.Address == DefaultEmailFromAddress && (cfg.MailDriver == MailDriverResend || cfg.AppEnv != AppEnvDevelopment) {
		return errDefaultEmailFrom
	}
	return nil
}

// validateSMTP checks the SMTP settings (ADR-056: any SMTP server works in
// production). Plaintext is development-only unless the operator opts in:
// emails carry sign-in codes and reset links.
func validateSMTP(cfg *Config) error {
	if cfg.MailDriver != MailDriverSMTP {
		return nil
	}
	if err := validateSMTPTLS(cfg); err != nil {
		return err
	}
	if (cfg.SMTPUsername == "") != (cfg.SMTPPassword == "") {
		return errSMTPAuthHalfSet
	}
	host, port, err := net.SplitHostPort(cfg.SMTPAddr)
	if err != nil || host == "" || port == "" {
		return errInvalidSMTPAddr
	}
	// net/smtp refuses AUTH PLAIN without TLS except to localhost; fail at
	// startup rather than on every send.
	if cfg.SMTPUsername != "" && cfg.SMTPTLS == SMTPTLSNone && !isLoopbackHost(host) {
		return errSMTPAuthPlaintext
	}
	return nil
}

// validateSMTPTLS checks SMTP_TLS: plaintext only in development, or with
// SMTP_ALLOW_INSECURE.
func validateSMTPTLS(cfg *Config) error {
	switch cfg.SMTPTLS {
	case SMTPTLSStartTLS, SMTPTLSImplicit:
		return nil
	case SMTPTLSNone:
		if cfg.AppEnv != AppEnvDevelopment && !cfg.SMTPAllowInsecure {
			return errSMTPInsecure
		}
		return nil
	default:
		return errInvalidSMTPTLS
	}
}

// isLoopbackHost reports whether net/smtp will send AUTH PLAIN to host
// without TLS: exactly localhost, 127.0.0.1 or ::1 (smtp.PlainAuth's rule).
func isLoopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// validateSignup checks SIGNUP_MODE (ADR-056).
func validateSignup(cfg *Config) error {
	switch cfg.SignupMode {
	case SignupOpen, SignupInvite, SignupClosed:
		return nil
	default:
		return errInvalidSignupMode
	}
}

// validWebOrigin reports whether raw is a bare origin (scheme and host, at
// most a trailing slash): https, or http in development.
func validWebOrigin(raw string, dev bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	return u.Scheme == schemeHTTPS || (u.Scheme == schemeHTTP && dev)
}

// validateArgon2Params enforces sane ranges for the Argon2id cost parameters:
// memory 1–1048576 KiB (1 GiB), iterations 1–10, parallelism 1–16.
func validateArgon2Params(cfg *Config) error {
	if cfg.Argon2MemoryKiB < 1 || cfg.Argon2MemoryKiB > 1048576 ||
		cfg.Argon2Iterations < 1 || cfg.Argon2Iterations > 10 ||
		cfg.Argon2Parallelism < 1 || cfg.Argon2Parallelism > 16 {
		return errInvalidArgon2Params
	}
	return nil
}

// Google sign-in defaults (Slice 4.6).
const (
	// GoogleCallbackPath is the API's callback path.
	GoogleCallbackPath = "/api/v1/auth/oauth/google/callback"
	// DefaultGoogleRedirectURL is the callback in local development.
	DefaultGoogleRedirectURL = "http://localhost:8080" + GoogleCallbackPath
	// DefaultGoogleIssuerURL is Google's OpenID Connect issuer.
	DefaultGoogleIssuerURL = "https://accounts.google.com"
)

// GoogleEnabled reports whether Google sign-in is configured.
func (c *Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != ""
}

// validateGoogle checks the Google sign-in settings when they're used,
// filling in the defaults.
func validateGoogle(cfg *Config) error {
	if (cfg.GoogleClientID == "") != (cfg.GoogleClientSecret == "") {
		return errGoogleHalfConfigured
	}
	dev := cfg.AppEnv == AppEnvDevelopment
	if cfg.GoogleIssuerURL != "" && !dev {
		return errGoogleIssuerNotDev
	}
	if cfg.GoogleIssuerURL == "" {
		cfg.GoogleIssuerURL = DefaultGoogleIssuerURL
	}
	if cfg.GoogleRedirectURL == "" {
		cfg.GoogleRedirectURL = DefaultGoogleRedirectURL
	}
	if cfg.GoogleEnabled() && !validCallbackURL(cfg.GoogleRedirectURL, GoogleCallbackPath, dev) {
		return errInvalidGoogleRedirect
	}
	return nil
}

// GitHub sign-in defaults (Slice 4.7).
const (
	// GitHubCallbackPath is the API's callback path.
	GitHubCallbackPath = "/api/v1/auth/oauth/github/callback"
	// DefaultGitHubRedirectURL is the callback in local development.
	DefaultGitHubRedirectURL = "http://localhost:8080" + GitHubCallbackPath
	// DefaultGitHubURL and DefaultGitHubAPIURL are GitHub's.
	DefaultGitHubURL    = "https://github.com"
	DefaultGitHubAPIURL = "https://api.github.com"
)

// GitHubEnabled reports whether GitHub sign-in is configured.
func (c *Config) GitHubEnabled() bool {
	return c.GitHubClientID != "" && c.GitHubClientSecret != ""
}

// validateGitHub checks the GitHub sign-in settings when they're used,
// filling in the defaults.
func validateGitHub(cfg *Config) error {
	if (cfg.GitHubClientID == "") != (cfg.GitHubClientSecret == "") {
		return errGitHubHalfConfigured
	}
	dev := cfg.AppEnv == AppEnvDevelopment
	if (cfg.GitHubURL != "" || cfg.GitHubAPIURL != "") && !dev {
		return errGitHubURLNotDev
	}
	cfg.GitHubURL = orDefault(cfg.GitHubURL, DefaultGitHubURL)
	cfg.GitHubAPIURL = orDefault(cfg.GitHubAPIURL, DefaultGitHubAPIURL)
	cfg.GitHubRedirectURL = orDefault(cfg.GitHubRedirectURL, DefaultGitHubRedirectURL)
	if cfg.GitHubEnabled() && !validCallbackURL(cfg.GitHubRedirectURL, GitHubCallbackPath, dev) {
		return errInvalidGitHubRedirect
	}
	return nil
}

// Generic OpenID Connect sign-in defaults (Slice 9.4).
const (
	// OIDCCallbackPath is the API's callback path.
	OIDCCallbackPath = "/api/v1/auth/oauth/oidc/callback"
	// DefaultOIDCRedirectURL is the callback in local development.
	DefaultOIDCRedirectURL = "http://localhost:8080" + OIDCCallbackPath
	maxOIDCNameLen         = 40
)

// OIDCEnabled reports whether OpenID Connect sign-in is configured.
func (c *Config) OIDCEnabled() bool {
	return c.OIDCIssuerURL != "" && c.OIDCClientID != "" && c.OIDCClientSecret != ""
}

// validateOIDC checks the OpenID Connect settings when they're used,
// filling in the defaults. SSO_REQUIRED needs them.
func validateOIDC(cfg *Config) error {
	set := 0
	for _, v := range []string{cfg.OIDCIssuerURL, cfg.OIDCClientID, cfg.OIDCClientSecret} {
		if v != "" {
			set++
		}
	}
	if set != 0 && set != 3 {
		return errOIDCHalfConfigured
	}
	if cfg.SSORequired && set == 0 {
		return errSSONeedsOIDC
	}
	if set == 0 {
		return nil
	}
	dev := cfg.AppEnv == AppEnvDevelopment
	if !validIssuerURL(cfg.OIDCIssuerURL, dev) {
		return errInvalidOIDCIssuer
	}
	cfg.OIDCDisplayName = strings.TrimSpace(cfg.OIDCDisplayName)
	if !validDisplayName(cfg.OIDCDisplayName) {
		return errInvalidOIDCName
	}
	cfg.OIDCRedirectURL = orDefault(cfg.OIDCRedirectURL, DefaultOIDCRedirectURL)
	if !validCallbackURL(cfg.OIDCRedirectURL, OIDCCallbackPath, dev) {
		return errInvalidOIDCRedirect
	}
	return nil
}

// validIssuerURL reports whether raw can be an issuer: https (http in
// development), a host, and no credentials, query or fragment.
func validIssuerURL(raw string, dev bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return secureScheme(u, dev)
}

// secureScheme reports whether u is https, or http in development.
func secureScheme(u *url.URL, dev bool) bool {
	return u.Scheme == schemeHTTPS || (u.Scheme == schemeHTTP && dev)
}

// validDisplayName reports whether name is 1-40 printable characters.
func validDisplayName(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > maxOIDCNameLen {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// validCallbackURL reports whether raw is the API's callback URL at path:
// https (http in development), with nothing else.
func validCallbackURL(raw, path string, dev bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != path {
		return false
	}
	return secureScheme(u, dev)
}
