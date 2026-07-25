# ADR 022 — Env loading via caarlos0/env, not viper

**Status:** Accepted
**Date:** 2026-07-25
**Context:** API Service

## Context

Until this ADR, `config.Load` used `spf13/viper` to read environment variables
into the `Config` struct. In practice viper was used as **only** an env-var
reader with defaults — none of the features that justify viper's weight were in
play:

- **No config files.** No yaml/toml/json/hcl is read; the only file involvement
  is `joho/godotenv` loading `.env` into the process environment.
- **No live reload.** Nothing calls `viper.WatchConfig` / `OnConfigChange`;
  config is read exactly once at startup.
- **No remote provider.** No Consul/Etcd; `ENV_VARS.md` §8 actively prescribes
  the opposite for secrets (inject via a real secrets manager as env).
- **No flag/env/file precedence merging.** There is no CLI flag layer.

What viper *did* cost was concrete:

- **Dependency weight.** viper pulled in ~10 transitive modules — `fsnotify`,
  `spf13/afero`, `spf13/cast`, `spf13/pflag`, `go-viper/mapstructure`,
  `subosito/gotenv`, `sagikazarmark/locafero`, `sourcegraph/conc`,
  `go.yaml.in/yaml/v3`, `fsnotify` — none of which the app uses directly. Larger
  supply chain, slower builds, more audit surface.
- **Three places to keep in sync per variable.** Each variable appeared in the
  `mapstructure:"X"` tag, the `BindEnv` list, and (if it had a default)
  `setDefaults`. Adding a variable meant touching all three.
- **Global state.** viper holds package-global state, so the `Load` tests each
  needed `viper.Reset()` to avoid bleeding across tests — friction that exists
  only because of the library's design, not the problem's.

The need was always narrow: read `os.Getenv` into a typed struct with defaults
and decent type decoding.

## Decision

Swap `viper.Unmarshal` for `caarlos0/env/v11`'s `env.Parse`. `godotenv` stays
for `.env` loading (it is orthogonal — it only populates the process env).

### 1. One tag per field, name + default co-located

`mapstructure:"X"` became `env:"X"`, and `setDefaults` was deleted: each
optional variable's default lives next to its field as `envDefault:"..."`. A
variable now has exactly one source of truth.

    AppPort                     int    `env:"APP_PORT" envDefault:"8080"`
    DatabaseMaxOpenConns        int    `env:"DATABASE_MAX_OPEN_CONNS" envDefault:"25"`
    JWTIssuer                   string `env:"JWT_ISSUER" envDefault:"vaultly"`
    Argon2MemoryKiB             uint32 `env:"ARGON2_MEMORY_KIB" envDefault:"19456"` // 19 MiB (OWASP)

The `BindEnv` loop is gone — `env.Parse` reads the process environment directly.

### 2. Required checks stay centralised in `validate()`

`caarlos0/env` supports a `,required` tag option; we deliberately do **not** use
it. Every required/presence check stays in `validate()`, so there is exactly one
place that decides what is required and which sentinel error it returns. Callers
matching via `errors.Is` (and the tests in `config_test.go`) do not need to care
whether a field was rejected at parse time or at validation time.

### 3. The two CSV-list fields keep reading `os.Getenv` directly

`TRUSTED_PROXIES` and `APP_CORS_ORIGINS` are comma-separated lists that need
whitespace-trimming and blank-collapsing the env library's built-in
`envSeparator` splitting does not do. They stay on `os.Getenv` + the existing
`splitCSV` helper. This is the same decision ADR-020 reached for
`TRUSTED_PROXIES`; the library swap does not change it.

## Consequences

- **Smaller dependency graph.** viper and its ~10 transitive modules are gone;
  `caarlos0/env` is a single, dependency-light package. Faster builds, smaller
  audit/supply-chain surface.
- **Single source of truth per field.** Name and default sit on the field;
  adding a variable is one struct line, not three.
- **Stricter, in a good way.** `env.Parse` fails fast on a malformed value
  (e.g. `DATABASE_MAX_OPEN_CONNS=abc`) and rejects negative or overflowing
  values for the unsigned `uint32`/`uint8` Argon2 fields at parse time — the
  `TestLoad_PopulatesArgon2ParamsFromEnv` comment now reflects reality. The
  `validate()` range checks layer on top.
- **No more global state in tests.** Every `viper.Reset()` is removed; the
  `Load` tests read only `os.Getenv`, which `t.Setenv` controls cleanly.
- **Documented empty-string behaviour.** For a field with an `envDefault`, an
  empty-string env value falls back to the default (verified against
  `caarlos0/env`'s `getOr`). So `APP_PORT=""` yields `8080`, not a parse error —
  safe for optional fields, and irrelevant for required fields (which have no
  default and are caught by `validate()` as empty). This is locked in by
  `TestLoad_AppliesDefaultsForOptionalVars`.
- **Trade-off: defaults live as string literals in tags.** `envDefault:"development"`
  can't reference the `AppEnvDevelopment` const. In practice the canonical env
  name never changes, so this is acceptable; the const still governs everywhere
  the value is *compared*.

## Alternatives considered

- **Keep viper.** Rejected: its differentiating features (files, watch/reload,
  remote providers, precedence merging) are all out of scope, so its dependency
  weight and global state buy nothing.
- **Hand-rolled `os.Getenv` parser.** Rejected: reinvents type decoding —
  including the `uint32`/`uint8` Argon2 fields and `time.Duration` — that the
  library already does correctly and tests for.
- **koanf / kelseonfig (composable config libs).** Rejected: same overkill as
  viper for a flat env-var struct; re-introduces the file/merge complexity we
  are deliberately avoiding.
- **`godotenv` alone.** Rejected: `godotenv` only loads `.env` into the process
  env; it does not decode values into a typed struct, which is the actual job
  here.
- **`caarlos0/env` `,required` tags for required fields.** Rejected for the
  reason in §2: centralised `validate()` is the single source of required-ness
  and sentinel errors.

## Out of scope

- **Feature flags.** Planned `FEATURE_*` booleans (see `ENV_VARS.md` §3.13) are
  plain `bool` fields; `caarlos0/env` handles them with
  `env:"..." envDefault:"true"`. No new library is needed, and certainly not
  viper.
- **Dynamic / hot-reloadable config.** Not on the roadmap. If genuinely dynamic
  feature flags are ever needed, the right tool is a dedicated mechanism (a
  `feature_flags` table, Flipt, or Unleash), not viper's fsnotify file watcher.
- **Remote config (Consul/Etcd).** Not on the roadmap, and contrary to the
  secrets-manager posture in `ENV_VARS.md` §8.

## References

- `docs/ENV_VARS.md` §2 (How Variables Are Loaded)
- [ADR 018 — Argon2id password hashing](018-argon2id-password-hashing.md) — the
  unsigned cost parameters `caarlos0/env` decodes straight from env strings
- [ADR 020 — Session IP persistence + trusted proxies](020-session-ip-trusted-proxies.md)
  — the explicit-slice-parse decision this swap preserves
- Config: `apps/api/internal/config/config.go`
