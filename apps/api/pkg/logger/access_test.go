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

// logAccess emits one access record through a logger built for the given env,
// capturing its output in a buffer. Color is off (the zero value).
func logAccess(t *testing.T, env string, fields ...zap.Field) string {
	return logAccessWith(t, env, false, fields...)
}

// logAccessWith is logAccess with explicit control over the Color flag, so color
// tests can force it on without depending on whether stdout is a TTY.
func logAccessWith(t *testing.T, env string, color bool, fields ...zap.Field) string {
	t.Helper()
	var buf bytes.Buffer
	log, err := newAccessLoggerWith(&Config{Environment: env, Level: "info", Color: color}, zapcore.AddSync(&buf), zapcore.InfoLevel)
	require.NoError(t, err)
	log.Info("http request", fields...)
	return strings.TrimRight(buf.String(), "\n")
}

func TestNewAccessLogger_DevRendersPositional(t *testing.T) {
	line := logAccess(t, "development",
		zap.String("method", "GET"),
		zap.String("path", "/api/v1/users/me"),
		zap.Int("status", 200),
		zap.Int("bytes", 1234),
		zap.Duration("duration", 12*time.Millisecond),
		zap.String("request_id", "HkLm9xQ"),
		zap.String("client_ip", "127.0.0.1"),
	)
	t.Logf("emitted: %s", line)

	// Leading timestamp + level, then the positional core, then key= extras.
	assert.Regexp(t, `^\d\d:\d\d:\d\d\.\d{3} INFO  200 `, line)
	assert.Contains(t, line, "INFO  200     12ms GET    /api/v1/users/me  1234B ip=127.0.0.1 rid=HkLm9xQ")

	// No key= noise on the positional fields, and no JSON braces.
	assert.NotContains(t, line, "method=")
	assert.NotContains(t, line, "status=")
	assert.NotContains(t, line, "{")
}

// TestNewAccessLogger_DevEscapesRequestValues: a percent-decoded path or a
// request-ID header holding a newline or terminal escapes stays on one line,
// quoted and escaped, and a missing field still renders empty.
func TestNewAccessLogger_DevEscapesRequestValues(t *testing.T) {
	line := logAccess(t, "development",
		zap.String("method", "GET"),
		zap.String("path", "/x\n2026-01-01 INFO forged\x1b[2J"),
		zap.Int("status", 404),
		zap.Int("bytes", 0),
		zap.Duration("duration", time.Millisecond),
		zap.String("request_id", "a\x1b]0;pwned\x07"),
	)

	assert.NotContains(t, line, "\n", "one record, one line")
	assert.NotContains(t, line, "\x1b", "no raw ESC")
	assert.NotContains(t, line, "\x07", "no raw BEL")
	assert.Contains(t, line, `GET    "/x\n2026-01-01 INFO forged\u001b[2J"  0B`)
	assert.Contains(t, line, `ip= rid="a\u001b]0;pwned\u0007"`)
}

func TestNewAccessLogger_DevErrorLevelPropagates(t *testing.T) {
	// The encoder uppercases whatever level the record carries, so a 500 logged
	// at Error still reads cleanly and stays a single line.
	var buf bytes.Buffer
	log, err := newAccessLoggerWith(&Config{Environment: "development"}, zapcore.AddSync(&buf), zapcore.InfoLevel)
	require.NoError(t, err)

	log.Error("http request",
		zap.String("method", "GET"),
		zap.String("path", "/api/v1/secrets/42"),
		zap.Int("status", 500),
		zap.Int("bytes", 0),
		zap.Duration("duration", 312*time.Millisecond),
		zap.String("request_id", "Zx9pQw"),
		zap.String("client_ip", "198.51.100.7"),
	)
	assert.Equal(t, 1, strings.Count(buf.String(), "\n"), "record must stay on one line")
	assert.Contains(t, buf.String(), "ERROR 500    312ms GET    /api/v1/secrets/42  0B ip=198.51.100.7 rid=Zx9pQw")

	buf.Reset()
	log.Error("http request", zap.Int("status", 500), zap.Error(errors.New("no route\nto host")))
	assert.Contains(t, buf.String(), ` error="no route\nto host"`, "why it failed, on the same line")
	assert.Equal(t, 1, strings.Count(buf.String(), "\n"))
}

func TestNewAccessLogger_ProductionEmitsJSON(t *testing.T) {
	line := logAccess(t, "production",
		zap.String("method", "GET"),
		zap.String("path", "/api/v1/users/me"),
		zap.Int("status", 200),
		zap.Int("bytes", 1234),
		zap.Duration("duration", 12*time.Millisecond),
		zap.String("request_id", "HkLm9xQ"),
		zap.String("client_ip", "127.0.0.1"),
	)
	t.Logf("emitted: %s", line)

	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	var obj map[string]any
	require.NoError(t, dec.Decode(&obj), "prod access log must be valid JSON")

	assert.Equal(t, "http request", obj["msg"])
	assert.Equal(t, "GET", obj["method"])
	assert.Equal(t, "/api/v1/users/me", obj["path"])
	assert.Equal(t, json.Number("200"), obj["status"])
	assert.Equal(t, json.Number("1234"), obj["bytes"])
	assert.Equal(t, "HkLm9xQ", obj["request_id"])
}

func TestNewAccessLogger_ProductionSamplesUnderFlood(t *testing.T) {
	var buf bytes.Buffer
	log, err := newAccessLoggerWith(&Config{Environment: "production"}, zapcore.AddSync(&buf), zapcore.InfoLevel)
	require.NoError(t, err)

	// A flood well past accessSampleFirst in one tick: the sampler must drop the
	// bulk of records. (Dev is unsampled, so this is production-only.)
	const total = 300
	for i := 0; i < total; i++ {
		log.Info("http request", zap.String("method", "GET"), zap.Int("status", 200))
	}

	emitted := strings.Count(buf.String(), "\n")
	t.Logf("emitted %d of %d access records", emitted, total)
	assert.Less(t, emitted, total, "sampling should drop access records under flood")

	buf.Reset()
	for range total {
		log.Error("http request", zap.String("method", "GET"), zap.Int("status", 500))
	}
	assert.Equal(t, total, strings.Count(buf.String(), "\n"), "errors are never dropped")
}

// TestAccessFieldString covers the three field types the access middleware
// emits (String/Int64/Duration) plus the default branch for any other type.
func TestAccessFieldString(t *testing.T) {
	assert.Equal(t, "GET", accessFieldString(zap.String("method", "GET")))
	assert.Equal(t, "200", accessFieldString(zap.Int("status", 200)))
	assert.Equal(t, "12ms", accessFieldString(zap.Duration("duration", 12*time.Millisecond)))
	// A non-access field type falls through to a best-effort Go string.
	assert.Equal(t, "42", accessFieldString(zap.Reflect("x", 42)))
}

// TestAccessLogEncoder_CloneKeepsType guards against an inherited Clone
// yielding a bare *logfmtEncoder (which would lose the positional rendering).
func TestAccessLogEncoder_CloneKeepsType(t *testing.T) {
	e := newAccessLogEncoder(testEncoderConfig(), true)
	clone, ok := e.Clone().(*accessLogEncoder)
	require.True(t, ok, "Clone must return an *accessLogEncoder, not a bare *logfmtEncoder")
	assert.True(t, clone.color, "clone inherits the color flag")
}

// TestNewAccessLogger covers the public constructor for both environments
// (otherwise 0%). It writes to os.Stdout, but construction is silent and we
// don't log through it, so the test produces no stdout noise.
func TestNewAccessLogger(t *testing.T) {
	t.Run("dev builds a logger", func(t *testing.T) {
		log, err := NewAccessLogger(&Config{Environment: "development", Level: "info"}, zapcore.InfoLevel)
		require.NoError(t, err)
		require.NotNil(t, log)
	})
	t.Run("prod builds a logger", func(t *testing.T) {
		log, err := NewAccessLogger(&Config{Environment: "production", Level: "info"}, zapcore.InfoLevel)
		require.NoError(t, err)
		require.NotNil(t, log)
	})
}
