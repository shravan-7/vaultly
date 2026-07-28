package logger

import (
	"os"
	"strings"
	"time"

	"go.uber.org/zap/zapcore"
	"golang.org/x/term"
)

// ANSI SGR (Select Graphic Rendition) foreground escape sequences used to
// highlight dev log output. Production never emits them — the JSON encoder is
// plain — so logs stay greppable and parseable by log shippers. They are
// constants rather than literals because goconst flags repeats ≥3.
const (
	ansiReset   = "\x1b[0m"
	ansiRed     = "\x1b[31m"
	ansiGreen   = "\x1b[32m"
	ansiYellow  = "\x1b[33m"
	ansiBlue    = "\x1b[34m"
	ansiMagenta = "\x1b[35m"
	ansiCyan    = "\x1b[36m"
)

// Slow-duration thresholds for the dev access log: yellow past warn, red past
// err. Tunable.
const (
	slowDurationWarn = 500 * time.Millisecond
	slowDurationErr  = time.Second
)

// ShouldColor reports whether log output should be colorized: never in
// production (escapes break grep and JSON parsers), and only when stdout is an
// interactive terminal elsewhere so redirected dev output stays clean. Pass the
// app's production flag (config.Config.IsProduction) so this helper stays free
// of environment-string vocabulary. Callers carry the result into Config.Color,
// keeping the encoders free of os/terminal dependencies and deterministic in
// tests.
func ShouldColor(isProduction bool) bool {
	if isProduction {
		return false
	}
	return term.IsTerminal(int(os.Stdout.Fd()))
}

// colorize wraps s in color ... reset when color is non-empty, else returns s
// unchanged. Each colored token is independently reset so adjacent colored
// fields don't bleed into one another or into the plain text between them.
func colorize(s, color string) string {
	if color == "" {
		return s
	}
	return color + s + ansiReset
}

// renderLevel returns the level string for the dev line: uppercased, and (when
// color is enabled) wrapped in its ANSI color. Shared by the app and access
// encoders so both color the level identically.
func renderLevel(l zapcore.Level, color bool) string {
	s := strings.ToUpper(l.String())
	if color {
		s = colorize(s, levelColor(l))
	}
	return s
}

// levelColor maps a zap level to its ANSI foreground color, mirroring
// zapcore.CapitalColorLevelEncoder's palette (debug magenta, info blue, warn
// yellow, error/fatal red). Empty means "no color".
func levelColor(l zapcore.Level) string {
	switch l {
	case zapcore.DebugLevel:
		return ansiMagenta
	case zapcore.InfoLevel:
		return ansiBlue
	case zapcore.WarnLevel:
		return ansiYellow
	case zapcore.ErrorLevel, zapcore.DPanicLevel, zapcore.PanicLevel, zapcore.FatalLevel:
		return ansiRed
	default:
		return ""
	}
}

// statusColor maps an HTTP status to a color by class: 2xx green, 3xx cyan, 4xx
// yellow, 5xx red. Anything else gets no color — the outcome is what matters,
// and an unknown outcome shouldn't be dressed up.
func statusColor(status int) string {
	switch {
	case status >= 200 && status < 300:
		return ansiGreen
	case status >= 300 && status < 400:
		return ansiCyan
	case status >= 400 && status < 500:
		return ansiYellow
	case status >= 500 && status < 600:
		return ansiRed
	default:
		return ""
	}
}

// durationColor highlights slow request durations in the dev access log: red
// past slowDurationErr, yellow past slowDurationWarn. Fast requests get no color
// — coloring everything would just add noise.
func durationColor(d time.Duration) string {
	switch {
	case d >= slowDurationErr:
		return ansiRed
	case d >= slowDurationWarn:
		return ansiYellow
	default:
		return ""
	}
}
