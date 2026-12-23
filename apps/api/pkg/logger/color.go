package logger

import (
	"fmt"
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
	ansiBold    = "\x1b[1m"
	ansiDim     = "\x1b[2m"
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

// ShouldColor reports whether log output should be colored: never in
// production, and otherwise only when stdout is a terminal, so redirected
// output stays clean. NO_COLOR (no-color.org) turns it off and FORCE_COLOR on:
// `make dev` sets the latter, as it reads the services' output through a pipe.
func ShouldColor(isProduction bool) bool {
	if isProduction || os.Getenv("NO_COLOR") != "" {
		return false
	}
	if force := os.Getenv("FORCE_COLOR"); force != "" {
		return force != "0"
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

// renderLevel returns the level for a development line: uppercased, padded to
// the width of the usual ones so what follows lines up, and colored if asked.
func renderLevel(l zapcore.Level, color bool) string {
	s := fmt.Sprintf("%-5s", strings.ToUpper(l.String()))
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
