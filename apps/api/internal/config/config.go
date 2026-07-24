package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// Sentinel errors for required/validated config. Load wraps them as
// "config validation failed: <sentinel>", so the user-facing message is
// preserved while callers can still match on the underlying error via errors.Is.
var (
	errMissingDatabaseURL    = errors.New("DATABASE_URL is required")
	errMissingRedisURL       = errors.New("REDIS_URL is required")
	errMissingJWTPrivateKey  = errors.New("JWT_PRIVATE_KEY is required")
	errMissingJWTPublicKey   = errors.New("JWT_PUBLIC_KEY is required")
	errMissingVaultMasterKey = errors.New("VAULT_MASTER_KEY is required")
	errMissingCORSOrigins    = errors.New("APP_CORS_ORIGINS is required")
	errInvalidAppEnv         = errors.New("APP_ENV must be one of: development, staging, production")
	errInvalidArgon2Params   = errors.New("ARGON2_* params out of range: memory 1–1048576 KiB, iterations 1–10, parallelism 1–16")
)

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
// Variables are loaded from environment variables using Viper.
type Config struct {
	// Server
	AppEnv  string `mapstructure:"APP_ENV"`
	AppPort int    `mapstructure:"APP_PORT"`

	// TrustedProxies is the list of IPs/CIDRs allowed to set X-Forwarded-For,
	// which Gin's ClientIP honors. Default is loopback-only; set TRUSTED_PROXIES
	// to your reverse proxy's address when deployed behind one. Set manually in
	// Load (comma-separated env values don't mapstructure-decode into a slice).
	TrustedProxies []string

	// CORSAllowedOrigins is the list of origins the CORS middleware permits
	// (Access-Control-Allow-Origin). Required — credentials mode is on, so the
	// allowlist is security-critical and has no implicit default; set
	// APP_CORS_ORIGINS explicitly (e.g. the web app origin(s)). Set manually in
	// Load for the same reason as TrustedProxies.
	CORSAllowedOrigins []string

	// Database
	DatabaseURL             string `mapstructure:"DATABASE_URL"`
	DatabaseMaxOpenConns    int    `mapstructure:"DATABASE_MAX_OPEN_CONNS"`
	DatabaseMaxIdleConns    int    `mapstructure:"DATABASE_MAX_IDLE_CONNS"`
	DatabaseConnMaxLifetime int    `mapstructure:"DATABASE_CONN_MAX_LIFETIME_MINUTES"`

	// Redis
	RedisURL        string `mapstructure:"REDIS_URL"`
	RedisMaxRetries int    `mapstructure:"REDIS_MAX_RETRIES"`
	RedisPoolSize   int    `mapstructure:"REDIS_POOL_SIZE"`

	// JWT
	JWTPrivateKey            string `mapstructure:"JWT_PRIVATE_KEY"`
	JWTPublicKey             string `mapstructure:"JWT_PUBLIC_KEY"`
	JWTAccessTokenTTLMinutes int    `mapstructure:"JWT_ACCESS_TOKEN_TTL_MINUTES"`
	JWTRefreshTokenTTLDays   int    `mapstructure:"JWT_REFRESH_TOKEN_TTL_DAYS"`
	JWTIssuer                string `mapstructure:"JWT_ISSUER"`
	JWTAccessTTL             time.Duration
	JWTRefreshTTL            time.Duration

	// Encryption
	VaultMasterKey string `mapstructure:"VAULT_MASTER_KEY"`

	// Password hashing (Argon2id) — see ADR-018. SaltLength and KeyLength are
	// fixed (not tunable); only the cost parameters are exposed. They are
	// unsigned on purpose: these are non-negative sizes/counts, and matching
	// argon2's uint32/uint8 parameter types avoids narrowing conversions (and
	// the gosec G115 nolints they'd require) at the wiring boundary.
	Argon2MemoryKiB   uint32 `mapstructure:"ARGON2_MEMORY_KIB"`
	Argon2Iterations  uint32 `mapstructure:"ARGON2_ITERATIONS"`
	Argon2Parallelism uint8  `mapstructure:"ARGON2_PARALLELISM"`
}

// Load reads environment variables and returns a Config struct.
// It looks for a .env file in the current directory but does not fail if missing.
func Load() (*Config, error) {
	// Load .env file if present (silently ignore if missing)
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to load .env file: %w", err)
	}

	viper.SetEnvPrefix("")

	// Bind all environment variables to Viper
	envVars := []string{
		// Server
		"APP_ENV", "APP_PORT", "TRUSTED_PROXIES", "APP_CORS_ORIGINS",
		// Database
		"DATABASE_URL", "DATABASE_MAX_OPEN_CONNS", "DATABASE_MAX_IDLE_CONNS", "DATABASE_CONN_MAX_LIFETIME_MINUTES",
		// Redis
		"REDIS_URL", "REDIS_MAX_RETRIES", "REDIS_POOL_SIZE",
		// JWT
		"JWT_PRIVATE_KEY", "JWT_PUBLIC_KEY", "JWT_ACCESS_TOKEN_TTL_MINUTES", "JWT_REFRESH_TOKEN_TTL_DAYS", "JWT_ISSUER",
		// Encryption
		"VAULT_MASTER_KEY",
		// Password hashing (Argon2id)
		"ARGON2_MEMORY_KIB", "ARGON2_ITERATIONS", "ARGON2_PARALLELISM",
	}

	for _, envVar := range envVars {
		if err := viper.BindEnv(envVar); err != nil {
			return nil, fmt.Errorf("failed to bind %s: %w", envVar, err)
		}
	}

	// Set defaults
	setDefaults()

	// Read into config
	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// TrustedProxies and CORSAllowedOrigins are comma-separated env values;
	// viper does not split env strings into slices, so parse them explicitly
	// before validate() — CORSAllowedOrigins is required, and the check needs
	// the parsed slice. TrustedProxies defaults to loopback-only when unset.
	cfg.TrustedProxies = parseTrustedProxies(viper.GetString("TRUSTED_PROXIES"))
	cfg.CORSAllowedOrigins = parseCORSAllowedOrigins(viper.GetString("APP_CORS_ORIGINS"))

	// Validate required fields
	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	// Convert duration fields
	cfg.JWTAccessTTL = time.Duration(cfg.JWTAccessTokenTTLMinutes) * time.Minute
	cfg.JWTRefreshTTL = time.Duration(cfg.JWTRefreshTokenTTLDays) * 24 * time.Hour

	return &cfg, nil
}

// defaultTrustedProxies is the loopback-only default: only a proxy on the local
// machine is trusted to set X-Forwarded-For. Override with TRUSTED_PROXIES (a
// comma-separated list of IPs/CIDRs) when deployed behind a known reverse proxy
// — e.g. an AWS ALB's range, or Cloudflare's IPs. See ADR-020.
var defaultTrustedProxies = []string{"127.0.0.0/8", "::1/128"}

// splitCSV splits a comma-separated env value into trimmed, non-empty entries.
// An empty/unset value (or only blanks) yields def. Viper does not split env
// strings into slices, so the list-shaped config values route through this.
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
// loopback-only set. Individual entries are validated by Gin's
// SetTrustedProxies at startup.
func parseTrustedProxies(raw string) []string {
	return splitCSV(raw, defaultTrustedProxies)
}

// parseCORSAllowedOrigins splits APP_CORS_ORIGINS into origins. Unlike
// parseTrustedProxies it has no default: the allowlist is required (validated in
// validate()) because credentials mode is on, so an implicit localhost fallback
// would mask a misconfigured deployment. The CORS middleware rejects a "*"
// entry at runtime (incompatible with credentials mode).
func parseCORSAllowedOrigins(raw string) []string {
	return splitCSV(raw, nil)
}

func setDefaults() {
	// Server
	viper.SetDefault("APP_ENV", AppEnvDevelopment)
	viper.SetDefault("APP_PORT", 8080)

	// Database
	viper.SetDefault("DATABASE_MAX_OPEN_CONNS", 25)
	viper.SetDefault("DATABASE_MAX_IDLE_CONNS", 5)
	viper.SetDefault("DATABASE_CONN_MAX_LIFETIME_MINUTES", 30)

	// Redis
	viper.SetDefault("REDIS_MAX_RETRIES", 3)
	viper.SetDefault("REDIS_POOL_SIZE", 10)

	// JWT
	viper.SetDefault("JWT_ACCESS_TOKEN_TTL_MINUTES", 15)
	viper.SetDefault("JWT_REFRESH_TOKEN_TTL_DAYS", 7)
	viper.SetDefault("JWT_ISSUER", "vaultly")

	// Password hashing (Argon2id) — OWASP Password Storage Cheat Sheet defaults.
	viper.SetDefault("ARGON2_MEMORY_KIB", 19456) // 19 MiB
	viper.SetDefault("ARGON2_ITERATIONS", 2)
	viper.SetDefault("ARGON2_PARALLELISM", 1)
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
	if cfg.VaultMasterKey == "" {
		return errMissingVaultMasterKey
	}
	if len(cfg.CORSAllowedOrigins) == 0 {
		return errMissingCORSOrigins
	}

	// Validate format
	if _, ok := validAppEnvs[cfg.AppEnv]; !ok {
		return errInvalidAppEnv
	}

	// Argon2id password-hash parameters — bounded so a misconfigured env fails
	// fast at startup with a clear error instead of a confusing argon2 failure
	// (or silent fallback to defaults). OWASP defaults are within range.
	return validateArgon2Params(cfg)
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
