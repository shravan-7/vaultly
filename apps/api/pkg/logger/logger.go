package logger

import (
	"fmt"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Config holds logger configuration.
type Config struct {
	Environment string // development, staging, production
	Level       string // debug, info, warn, error
}

// Initialize builds and returns a *zap.Logger that writes to stdout, configured
// for the given environment. The caller owns the returned logger and threads it
// through component constructors — there is no package-global instance, so every
// log site declares its dependency explicitly (injectable, testable, and no
// nil-deref before initialization).
func Initialize(cfg *Config) (*zap.Logger, error) {
	return newLogger(cfg, zapcore.AddSync(os.Stdout))
}

// newLogger builds a *zap.Logger writing to ws. It is split out from Initialize
// so tests can inject a buffer and assert the encoded output directly.
//
// Encoding follows the standard split: production emits JSON (machine-parseable
// for log aggregators), while development/staging emit logfmt (key=value) for
// human reading — no JSON braces around fields, single-space segments, and
// human-friendly durations (12ms rather than 0.012).
func newLogger(cfg *Config, ws zapcore.WriteSyncer) (*zap.Logger, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}

	// The Encode* hooks drive the production JSON encoder; the logfmt encoder
	// formats time/level/duration itself and ignores them.
	encoderConfig := defaultEncoderConfig()

	var encoder zapcore.Encoder
	if cfg.Environment == "production" {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoder = newLogfmtEncoder(&encoderConfig)
	}

	core := zapcore.NewCore(encoder, ws, level)
	return zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel)), nil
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

// defaultEncoderConfig is the shared key set and Encode* hooks for both the app
// logger and the access logger. The logfmt/access encoders format time, level
// and duration themselves, so these hooks only affect the production JSON path.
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
		EncodeTime:     zapcore.ISO8601TimeEncoder,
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
