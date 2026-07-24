package config

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		VaultMasterKey: "x",
		AppEnv:         testEnv,
		// Required allowlist (credentials CORS) — no default.
		CORSAllowedOrigins: []string{"http://localhost:3000"},
		// OWASP Argon2id defaults — within the validated range.
		Argon2MemoryKiB:   19456,
		Argon2Iterations:  2,
		Argon2Parallelism: 1,
	}
}

func TestValidate_AcceptsOWASPDefaults(t *testing.T) {
	assert.NoError(t, validate(validConfig()))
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

// TestLoad_PopulatesArgon2ParamsFromEnv confirms Viper deserialises env strings
// into the unsigned Argon2 fields (uint32/uint8). This is the reason the fields
// are typed unsigned — so no narrowing conversion is needed at the wiring
// boundary. Negative or out-of-range uint8 values are rejected at unmarshal.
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
		"VAULT_MASTER_KEY": "x",
	}
}

func TestLoad_PopulatesArgon2ParamsFromEnv(t *testing.T) {
	viper.Reset()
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
		assert.Equal(t, defaultTrustedProxies, parseTrustedProxies(""))
	})
	t.Run("only blanks fall back to the loopback default", func(t *testing.T) {
		assert.Equal(t, defaultTrustedProxies, parseTrustedProxies("  ,  , "))
	})
	t.Run("splits and trims a comma-separated list", func(t *testing.T) {
		assert.Equal(t,
			[]string{"10.0.0.0/8", "192.168.0.1"},
			parseTrustedProxies(" 10.0.0.0/8 , 192.168.0.1 "),
		)
	})
}

func TestLoad_TrustedProxiesFromEnv(t *testing.T) {
	viper.Reset()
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
	viper.Reset()
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, defaultTrustedProxies, cfg.TrustedProxies)
}

// Load rejects a missing APP_CORS_ORIGINS end-to-end (env → parse → validate).
func TestLoad_RequiresCORSOrigins(t *testing.T) {
	viper.Reset()
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	t.Setenv("APP_CORS_ORIGINS", "")

	_, err := Load()
	assert.ErrorIs(t, err, errMissingCORSOrigins)
}
