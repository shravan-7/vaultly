package logger

import (
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// ansiRe matches the CSI SGR sequences this package emits (\x1b[34m, \x1b[0m,
// ...). stripANSI removes them so assertions can be written against the plain
// line and stay readable regardless of palette changes.
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

func TestColorize(t *testing.T) {
	assert.Equal(t, "plain", colorize("plain", ""), "no color ⇒ passthrough")
	assert.Equal(t, "\x1b[32mok\x1b[0m", colorize("ok", ansiGreen))
}

func TestLevelColor(t *testing.T) {
	assert.Equal(t, ansiMagenta, levelColor(zapcore.DebugLevel))
	assert.Equal(t, ansiBlue, levelColor(zapcore.InfoLevel))
	assert.Equal(t, ansiYellow, levelColor(zapcore.WarnLevel))
	assert.Equal(t, ansiRed, levelColor(zapcore.ErrorLevel))
	assert.Equal(t, ansiRed, levelColor(zapcore.FatalLevel))
}

func TestStatusColor(t *testing.T) {
	assert.Equal(t, ansiGreen, statusColor(200))
	assert.Equal(t, ansiCyan, statusColor(304))
	assert.Equal(t, ansiYellow, statusColor(404))
	assert.Equal(t, ansiRed, statusColor(500))
	assert.Empty(t, statusColor(0), "unknown status ⇒ no color")
}

func TestDurationColor(t *testing.T) {
	assert.Empty(t, durationColor(10*time.Millisecond), "fast ⇒ no color")
	assert.Equal(t, ansiYellow, durationColor(slowDurationWarn), "≥ warn ⇒ yellow")
	assert.Equal(t, ansiRed, durationColor(slowDurationErr), "≥ err ⇒ red")
	assert.Equal(t, ansiRed, durationColor(2*time.Second))
}

func TestShouldColor(t *testing.T) {
	// Production is gated off unconditionally.
	assert.False(t, ShouldColor(true), "production ⇒ never color")

	t.Setenv("FORCE_COLOR", "1")
	assert.False(t, ShouldColor(true), "production never, even when forced")
	assert.True(t, ShouldColor(false))
	t.Setenv("FORCE_COLOR", "0")
	assert.False(t, ShouldColor(false))
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("NO_COLOR", "1")
	assert.False(t, ShouldColor(false), "NO_COLOR wins")
}

func TestNewLogger_DevColorsLevelWhenEnabled(t *testing.T) {
	log, buf := captureLoggerWith(t, "development", true)
	log.Info("hi")
	line := buf.String()
	t.Logf("emitted: %s", line)

	assert.Contains(t, line, "\x1b[34mINFO \x1b[0m", "INFO should be blue when color is on")
	// Stripping ANSI recovers the plain positional line.
	assert.Contains(t, stripANSI(line), ` INFO  hi  logger/`)
}

func TestNewLogger_DevColorOffByDefault(t *testing.T) {
	log, buf := captureLogger(t, "development")
	log.Info("hi")
	assert.NotContains(t, buf.String(), "\x1b[", "no escapes when Color is off")
}

func TestNewAccessLogger_DevColorsStatusLevelDuration(t *testing.T) {
	line := logAccessWith(t, "development", true,
		zap.String("method", "GET"),
		zap.String("path", "/api/v1/secrets/42"),
		zap.Int("status", 500),
		zap.Int("bytes", 0),
		zap.Duration("duration", 1200*time.Millisecond),
		zap.String("request_id", "Zx9pQw"),
		zap.String("client_ip", "198.51.100.7"),
	)
	t.Logf("emitted: %s", line)

	// 500 ⇒ red; INFO level ⇒ blue; 1.2s ≥ 1s ⇒ red duration.
	assert.Contains(t, line, "\x1b[31m500\x1b[0m")
	assert.Contains(t, line, "\x1b[34mINFO \x1b[0m")
	assert.Contains(t, line, "\x1b[31m    1.2s\x1b[0m")

	// Stripping ANSI recovers the plain positional access line.
	assert.Contains(t, stripANSI(line), "500     1.2s GET    /api/v1/secrets/42  0B ip=198.51.100.7 rid=Zx9pQw")
}
