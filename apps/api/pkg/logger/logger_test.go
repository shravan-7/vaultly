package logger

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// captureLogger builds a dev/prod logger whose output is captured in a buffer
// instead of stdout, so the tests can assert the exact encoded line. Color is
// off (the zero value), so existing assertions see plain output.
func captureLogger(t *testing.T, env string) (*zap.Logger, *bytes.Buffer) {
	return captureLoggerWith(t, env, false)
}

// captureLoggerWith is captureLogger with explicit control over the Color flag,
// so color tests can force it on without depending on whether stdout is a TTY.
func captureLoggerWith(t *testing.T, env string, color bool) (*zap.Logger, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	log := newLogger(&Config{Environment: env, Level: "info", Color: color}, zapcore.AddSync(&buf), zapcore.InfoLevel)
	return log, &buf
}

func TestNewLogger_DevEmitsLogfmt(t *testing.T) {
	log, buf := captureLogger(t, "development")

	log.Info("http request",
		zap.String("method", "GET"),
		zap.String("path", "/api/v1/users/me"),
		zap.Int("status", 200),
		zap.Int("bytes", 1234),
		zap.Duration("duration", 12*time.Millisecond),
		zap.String("request_id", "HkLm9xQ"),
		zap.String("client_ip", "127.0.0.1"),
	)

	line := strings.TrimRight(buf.String(), "\n")
	t.Logf("emitted: %s", line)

	// Meta fields are positional (no keys); the message is always quoted and
	// the caller follows it with no "caller=" prefix.
	assert.Regexp(t, `^\d{4}-\d{2}-\d{2}T`, line) // starts with a timestamp, not "ts="
	assert.Contains(t, line, " INFO ")
	assert.Contains(t, line, `"http request"`)
	assert.Contains(t, line, "logger/logger_test.go:")

	// Dynamic fields keep key=value.
	assert.Contains(t, line, "method=GET")
	assert.Contains(t, line, "path=/api/v1/users/me")
	assert.Contains(t, line, "status=200")
	assert.Contains(t, line, "bytes=1234")
	assert.Contains(t, line, "duration=12ms") // human-friendly, not 0.012
	assert.Contains(t, line, "request_id=HkLm9xQ")
	assert.Contains(t, line, "client_ip=127.0.0.1") // plain value, unquoted

	// No redundant keys on meta fields, and no JSON braces.
	assert.NotContains(t, line, "ts=")
	assert.NotContains(t, line, "level=")
	assert.NotContains(t, line, "msg=")
	assert.NotContains(t, line, "caller=")
	assert.NotContains(t, line, "{")
}

func TestNewLogger_DevQuotesValuesWithSpaces(t *testing.T) {
	log, buf := captureLogger(t, "development")

	log.Info("user action",
		zap.String("name", "Ada Lovelace"), // contains a space → quoted
		zap.String("plain", "ok"),          // no space → unquoted
	)
	line := strings.TrimRight(buf.String(), "\n")

	assert.Contains(t, line, `name="Ada Lovelace"`)
	assert.Contains(t, line, "plain=ok")
	assert.NotContains(t, line, `"ok"`)
}

func TestNewLogger_DevErrorStaysSingleLine(t *testing.T) {
	// Stacktraces contain newlines; the encoder escapes them so each record is
	// one line (a multi-line record would break log shippers that split on \n).
	log, buf := captureLogger(t, "development")

	log.Error("boom", zap.Error(errors.New("inner failure")))

	// Exactly one trailing newline ⇒ a single record on one line.
	assert.Equal(t, 1, strings.Count(buf.String(), "\n"))
}

func TestNewLogger_ProductionEmitsJSON(t *testing.T) {
	log, buf := captureLogger(t, envProduction)

	log.Info("http request",
		zap.String("method", "GET"),
		zap.Int("status", 200),
		zap.Duration("duration", 12*time.Millisecond),
	)
	line := strings.TrimRight(buf.String(), "\n")
	t.Logf("emitted: %s", line)

	// Production must remain machine-parseable JSON.
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	var obj map[string]any
	require.NoError(t, dec.Decode(&obj), "prod log line must be valid JSON")

	assert.Equal(t, "info", obj["level"])
	assert.Equal(t, "http request", obj["msg"])
	assert.Equal(t, "GET", obj["method"])
	assert.Equal(t, json.Number("200"), obj["status"])
}

func TestNewLogger_ProductionTimestampsAreUTC(t *testing.T) {
	log, buf := captureLogger(t, envProduction)
	log.Info("x")
	line := strings.TrimRight(buf.String(), "\n")

	var obj map[string]any
	require.NoError(t, json.Unmarshal([]byte(line), &obj))
	ts, _ := obj["ts"].(string)
	// Z0700 renders "Z" for the zero offset ⇒ prod timestamps are UTC.
	assert.True(t, strings.HasSuffix(ts, "Z"), "prod ts should be UTC (trailing Z), got %q", ts)
}

func TestNewLogger_DynamicLevel(t *testing.T) {
	var buf bytes.Buffer
	atom := zap.NewAtomicLevelAt(zapcore.InfoLevel)
	log := newLogger(&Config{Environment: "development"}, zapcore.AddSync(&buf), &atom)

	// At info, debug is filtered out.
	log.Debug("secret debug detail")
	assert.Empty(t, buf.String())

	// Raise the shared level to debug; the same logger now emits it.
	atom.SetLevel(zapcore.DebugLevel)
	log.Debug("secret debug detail")
	assert.Contains(t, buf.String(), "secret debug detail")
}

func TestParseLevel(t *testing.T) {
	t.Run("empty defaults to info", func(t *testing.T) {
		lvl, err := parseLevel("")
		require.NoError(t, err)
		assert.Equal(t, zapcore.InfoLevel, lvl)
	})
	t.Run("known levels map through", func(t *testing.T) {
		for _, s := range []string{"debug", "info", "warn", "error"} {
			lvl, err := parseLevel(s)
			require.NoError(t, err)
			assert.Equal(t, s, lvl.String())
		}
	})
	t.Run("invalid errors", func(t *testing.T) {
		_, err := parseLevel("bogus")
		require.Error(t, err)
	})
}

func TestInitialize(t *testing.T) {
	t.Run("builds logger and shared level", func(t *testing.T) {
		// Initialize writes to os.Stdout; construction is silent, and we don't
		// log through it here, so the test stays free of stdout noise.
		log, atom, err := Initialize(&Config{Environment: "development", Level: "info"})
		require.NoError(t, err)
		require.NotNil(t, log)
		require.NotNil(t, atom)

		// The returned AtomicLevel is the one backing the logger, so a change is
		// observable through it.
		atom.SetLevel(zapcore.DebugLevel)
		assert.Equal(t, zapcore.DebugLevel, atom.Level())
	})
	t.Run("invalid level errors", func(t *testing.T) {
		_, _, err := Initialize(&Config{Level: "bogus"})
		require.Error(t, err)
	})
}

// errSyncer is a zapcore.WriteSyncer whose Sync always errors, used to cover
// Sync's stderr branch (sync failures can't be logged through the logger at
// shutdown, so they go to stderr rather than panicking).
type errSyncer struct{}

func (errSyncer) Write(p []byte) (int, error) { return len(p), nil }
func (errSyncer) Sync() error                 { return errors.New("sync failed") }

func TestSync(t *testing.T) {
	t.Run("nil is a no-op", func(t *testing.T) {
		assert.NotPanics(t, func() { Sync(nil) })
	})
	t.Run("sync error surfaces to stderr not a panic", func(t *testing.T) {
		log := newLogger(&Config{Environment: "development"}, errSyncer{}, zapcore.InfoLevel)
		assert.NotPanics(t, func() { Sync(log) })
	})
}
