package logger

import (
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Config holds logger configuration.
type Config struct {
	Environment string // development, staging, production
	Level       string // debug, info, warn, error
	// Color, when true, ANSI-colorizes dev output (the app-log level; access-log
	// level, status, and slow duration). It is a no-op in production, whose JSON
	// encoder is always plain. Build it with ShouldColor.
	Color bool
}

// envProduction is the config.Environment value that selects production
// behavior (JSON output, UTC timestamps, access-log sampling). A constant
// rather than a repeated literal (goconst).
const envProduction = "production"

// IsProduction reports whether cfg selects production behavior. Centralizes the
// environment check so the prod/dev branches in this package (and ShouldColor)
// share one definition of "production" instead of repeating the string compare.
func (c *Config) IsProduction() bool {
	return c.Environment == envProduction
}

// Initialize builds a *zap.Logger that writes to stdout and returns the
// AtomicLevel backing it, so the caller can change the level at runtime (the
// access logger shares the same level — see NewAccessLogger). The caller owns
// both the logger and the level; there is no package-global instance, so every
// log site declares its dependency explicitly (injectable, testable, no
// nil-deref before initialization).
func Initialize(cfg *Config) (*zap.Logger, *zap.AtomicLevel, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, nil, err
	}
	atom := zap.NewAtomicLevelAt(level)
	return newLogger(cfg, zapcore.AddSync(os.Stdout), &atom), &atom, nil
}

// newLogger builds a *zap.Logger writing to ws, gated by enabler. It is split
// out from Initialize so tests can inject a buffer and assert the encoded
// output directly. Pass a *zap.AtomicLevel as enabler to make the level
// runtime-adjustable. It cannot fail, so it returns only the logger.
//
// Encoding follows the standard split: production emits JSON (machine-parseable,
// UTC timestamps, for log aggregators), while development/staging emit logfmt
// (key=value, local time) for human reading — no JSON braces around fields,
// single-space segments, and human-friendly durations (12ms rather than 0.012).
func newLogger(cfg *Config, ws zapcore.WriteSyncer, enabler zapcore.LevelEnabler) *zap.Logger {
	// The Encode* hooks drive the production JSON encoder; the logfmt encoder
	// formats time/level/duration itself and ignores them.
	encoderConfig := defaultEncoderConfig()

	var encoder zapcore.Encoder
	if cfg.IsProduction() {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoder = newLogfmtEncoder(&encoderConfig, cfg.Color)
	}

	core := zapcore.NewCore(encoder, ws, enabler)
	return zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
}

// parseLevel maps a config level string ("debug"/"info"/...) to a zapcore.Level,
// defaulting to info when empty.
func parseLevel(s string) (zapcore.Level, error) {
	level := zapcore.InfoLevel
	if s == "" {
		return level, nil
	}
	if err := level.UnmarshalText([]byte(s)); err != nil {
		return level, fmt.Errorf("invalid log level %q: %w", s, err)
	}
	return level, nil
}

// utcISO8601TimeEncoder formats the timestamp as ISO 8601 with millisecond
// precision in UTC, so production logs from any region align. The Z0700 layout
// renders a "Z" suffix for the zero offset. Dev encoders format local time
// themselves and never call this hook.
func utcISO8601TimeEncoder(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
	enc.AppendString(t.UTC().Format("2006-01-02T15:04:05.000Z0700"))
}

// defaultEncoderConfig is the shared key set and Encode* hooks for both the app
// logger and the access logger. The logfmt/access encoders format time, level
// and duration themselves, so these hooks only affect the production JSON path
// (UTC timestamps; durations in seconds for machine parsing).
func defaultEncoderConfig() zapcore.EncoderConfig {
	return zapcore.EncoderConfig{
		TimeKey:        "ts",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     utcISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}
}

// Sync flushes any buffered log entries for l. It writes sync errors to stderr,
// since the logger may be shutting down and logging the failure through the
// logger itself is unreliable at shutdown. A nil logger is a no-op.
func Sync(l *zap.Logger) {
	if l == nil {
		return
	}
	if err := l.Sync(); err != nil {
		fmt.Fprintf(os.Stderr, "logger sync error: %v\n", err)
	}
}
