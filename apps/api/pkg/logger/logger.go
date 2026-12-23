package logger

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Config holds logger configuration.
type Config struct {
	Environment string // development, staging, production
	Level       string // debug, info, warn, error
	// Color colors development's lines (see ShouldColor). JSON never is.
	Color bool
}

// envDevelopment is the Environment whose logs a person reads in a terminal.
// Anywhere else a log shipper does, so they're JSON.
const envDevelopment = "development"

// readable reports whether logs are lines for a person rather than JSON.
func (c *Config) readable() bool {
	return c.Environment == envDevelopment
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
// Development gets lines for a person (see logfmtEncoder); staging and
// production get JSON with UTC timestamps, for log aggregators.
func newLogger(cfg *Config, ws zapcore.WriteSyncer, enabler zapcore.LevelEnabler) *zap.Logger {
	// The Encode* hooks drive the production JSON encoder; the logfmt encoder
	// formats time/level/duration itself and ignores them.
	encoderConfig := defaultEncoderConfig()

	var encoder zapcore.Encoder
	if cfg.readable() {
		encoder = newLogfmtEncoder(&encoderConfig, cfg.Color)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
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
// logger itself is unreliable at shutdown. A nil logger is a no-op. A terminal
// or pipe has nothing to flush and says so with an error, which isn't one here.
func Sync(l *zap.Logger) {
	if l == nil {
		return
	}
	if err := l.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTTY) {
		fmt.Fprintf(os.Stderr, "logger sync error: %v\n", err)
	}
}
