package logger

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"
)

// logfmtTimeFormat is how a time among a record's fields is written.
const logfmtTimeFormat = "2006-01-02T15:04:05.000Z07:00"

// clockFormat is when a development line was logged: local time, no date.
const clockFormat = "15:04:05.000"

// logfmtEncoder writes a record as a line for a person, in development; JSON
// is for everything else. When, level and message come first, in columns, then
// the fields as key=value, then where it was logged:
//
//	14:32:01.487 INFO  starting vaultly api  env=development port=8080  api/main.go:49
//
// Values are quoted only if they'd be ambiguous otherwise, as in logfmt. An
// error's stack trace follows on lines of its own, indented.
type logfmtEncoder struct {
	cfg *zapcore.EncoderConfig
	// color colors the level and dims what's read least.
	color bool
	// pool backs the *buffer.Buffer returned from EncodeEntry (zap frees it
	// after writing). It is safe to share across clones.
	pool buffer.Pool
	// scratch holds fields added via the Add* methods. EncodeEntry renders on a
	// per-call clone so the shared encoder is never mutated by a log call.
	scratch bytes.Buffer
}

func newLogfmtEncoder(cfg *zapcore.EncoderConfig, color bool) *logfmtEncoder {
	return &logfmtEncoder{cfg: cfg, color: color, pool: buffer.NewPool()}
}

// Clone returns a fresh encoder sharing only the (safe) pool. zap calls this
// for logger.With(...) accumulation, which this codebase does not use.
func (e *logfmtEncoder) Clone() zapcore.Encoder {
	return &logfmtEncoder{cfg: e.cfg, color: e.color, pool: e.pool}
}

// EncodeEntry renders the record. It works on a per-call clone, so concurrent
// log calls never race on the shared encoder's scratch buffer.
func (e *logfmtEncoder) EncodeEntry(ent zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) { //nolint:gocritic // signature is mandated by the zapcore.Encoder interface
	local := &logfmtEncoder{cfg: e.cfg, color: e.color, pool: e.pool}

	var line bytes.Buffer
	writePrefix(&line, &ent, e.color)
	appendEscaped(&line, ent.Message)

	// Each field renders itself via its AddTo dispatch on the per-call encoder,
	// so every zap field type (String/Int/Duration/Error/...) is handled the
	// same way zap's own encoders handle it.
	for i := range fields {
		fields[i].AddTo(local)
	}
	if local.scratch.Len() > 0 {
		line.WriteString("  ")
		line.Write(local.scratch.Bytes())
	}
	if ent.Caller.Defined && e.cfg.CallerKey != "" {
		line.WriteString("  ")
		line.WriteString(dim(ent.Caller.TrimmedPath(), e.color))
	}
	line.WriteByte('\n')
	if ent.Stack != "" && e.cfg.StacktraceKey != "" {
		for frame := range strings.Lines(ent.Stack) {
			line.WriteString("    ")
			line.WriteString(dim(strings.TrimRight(frame, "\n"), e.color))
			line.WriteByte('\n')
		}
	}
	return flushLine(e.pool, &line)
}

// dim makes s stand back where colors are on.
func dim(s string, color bool) string {
	if !color {
		return s
	}
	return colorize(s, ansiDim)
}

// writePrefix writes the "<time> <LEVEL> " head shared by the app-log and
// access-log dev lines. Time and level are formatted here directly; the
// EncoderConfig Encode* hooks drive only the production JSON path. ent is taken
// by pointer because zapcore.Entry is a heavy value type.
func writePrefix(w *bytes.Buffer, ent *zapcore.Entry, color bool) {
	w.WriteString(dim(ent.Time.Format(clockFormat), color))
	w.WriteByte(' ')
	w.WriteString(renderLevel(ent.Level, color))
	w.WriteByte(' ')
}

// flushLine copies line into a pooled buffer for zap to write and free,
// completing an EncodeEntry. Shared by the app and access dev encoders so the
// tail (pool.Get → AppendString → return) isn't duplicated.
func flushLine(pool buffer.Pool, line *bytes.Buffer) (*buffer.Buffer, error) {
	out := pool.Get()
	out.AppendString(line.String())
	return out, nil
}

// appendKV writes a single "key=value" pair to w, preceded by a separating
// space when w is not empty. An empty key is skipped (a disabled context field
// such as an unset caller), since logfmt has no value-without-key form.
func appendKV(w *bytes.Buffer, key, val string) {
	if key == "" {
		return
	}
	if w.Len() > 0 {
		w.WriteByte(' ')
	}
	appendValue(w, key)
	w.WriteByte('=')
	appendValue(w, val)
}

// appendValue writes s, quoting and escaping it when it contains a logfmt-meaningful byte.
func appendValue(w *bytes.Buffer, s string) {
	if !needsQuoting(s) {
		w.WriteString(s)
		return
	}
	appendQuotedString(w, s)
}

// appendQuotedString wraps s in double quotes, escaping what would end or
// break the quoted value.
func appendQuotedString(w *bytes.Buffer, s string) {
	w.WriteByte('"')
	appendEscaped(w, quoteEscaper.Replace(s))
	w.WriteByte('"')
}

var quoteEscaper = strings.NewReplacer(`"`, `\"`, `\`, `\\`)

// appendEscaped writes s with its control characters (C0, DEL and C1, such as
// ESC or CSI) escaped, so what's logged can't start a line of its own or send
// escape sequences to the terminal reading the log.
func appendEscaped(w *bytes.Buffer, s string) {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\n':
			w.WriteString(`\n`)
		case r == '\r':
			w.WriteString(`\r`)
		case r == '\t':
			w.WriteString(`\t`)
		case r != utf8.RuneError && unicode.IsControl(r):
			fmt.Fprintf(w, `\u%04x`, r)
		default:
			// Includes invalid UTF-8, kept byte for byte.
			w.WriteString(s[i : i+size])
		}
		i += size
	}
}

// needsQuoting reports whether s must be wrapped in quotes for logfmt: it's
// empty, or holds a space, '=', '"', or a control character (which quoting
// then escapes).
func needsQuoting(s string) bool {
	if s == "" {
		return true
	}
	for _, r := range s {
		if r <= ' ' || r == '=' || r == '"' || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// formatDuration renders a duration with three digits, in the unit that keeps
// it readable: 850µs, 1.23ms, 12.3ms, 1.5s.
func formatDuration(d time.Duration) string {
	switch {
	case d < time.Microsecond:
		return strconv.FormatInt(d.Nanoseconds(), 10) + "ns"
	case d < time.Millisecond:
		return threeDigits(float64(d)/float64(time.Microsecond)) + "µs"
	case d < time.Second:
		return threeDigits(float64(d)/float64(time.Millisecond)) + "ms"
	default:
		return threeDigits(d.Seconds()) + "s"
	}
}

// threeDigits writes v with up to two decimals, fewer the larger it is.
func threeDigits(v float64) string {
	decimals := 2
	if v >= 100 {
		decimals = 0
	} else if v >= 10 {
		decimals = 1
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if decimals > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// --- ObjectEncoder (Add* methods) -------------------------------------------
//
// These render a field into the encoder's scratch buffer as key=value. They are
// the path by which zap renders a field's value (EncodeEntry dispatches each
// Field through AddTo). Flat scalars are the only field shapes this codebase
// logs; AddObject/AddArray/AddReflected are best-effort Go-string renderings
// kept for interface completeness.

func (e *logfmtEncoder) AddString(key, val string) { appendKV(&e.scratch, key, val) }

func (e *logfmtEncoder) AddInt(key string, val int) { appendKV(&e.scratch, key, strconv.Itoa(val)) }

func (e *logfmtEncoder) AddInt64(key string, val int64) {
	appendKV(&e.scratch, key, strconv.FormatInt(val, 10))
}

func (e *logfmtEncoder) AddInt32(key string, val int32) {
	appendKV(&e.scratch, key, strconv.FormatInt(int64(val), 10))
}

func (e *logfmtEncoder) AddInt16(key string, val int16) {
	appendKV(&e.scratch, key, strconv.FormatInt(int64(val), 10))
}

func (e *logfmtEncoder) AddInt8(key string, val int8) {
	appendKV(&e.scratch, key, strconv.FormatInt(int64(val), 10))
}

func (e *logfmtEncoder) AddUint(key string, val uint) {
	appendKV(&e.scratch, key, strconv.FormatUint(uint64(val), 10))
}

func (e *logfmtEncoder) AddUint64(key string, val uint64) {
	appendKV(&e.scratch, key, strconv.FormatUint(val, 10))
}

func (e *logfmtEncoder) AddUint32(key string, val uint32) {
	appendKV(&e.scratch, key, strconv.FormatUint(uint64(val), 10))
}

func (e *logfmtEncoder) AddUint16(key string, val uint16) {
	appendKV(&e.scratch, key, strconv.FormatUint(uint64(val), 10))
}

func (e *logfmtEncoder) AddUint8(key string, val uint8) {
	appendKV(&e.scratch, key, strconv.FormatUint(uint64(val), 10))
}

func (e *logfmtEncoder) AddUintptr(key string, val uintptr) {
	appendKV(&e.scratch, key, strconv.FormatUint(uint64(val), 10))
}

func (e *logfmtEncoder) AddFloat64(key string, val float64) {
	appendKV(&e.scratch, key, strconv.FormatFloat(val, 'f', -1, 64))
}

func (e *logfmtEncoder) AddFloat32(key string, val float32) {
	appendKV(&e.scratch, key, strconv.FormatFloat(float64(val), 'f', -1, 32))
}

func (e *logfmtEncoder) AddBool(key string, val bool) {
	appendKV(&e.scratch, key, strconv.FormatBool(val))
}

func (e *logfmtEncoder) AddDuration(key string, val time.Duration) {
	appendKV(&e.scratch, key, formatDuration(val))
}

func (e *logfmtEncoder) AddTime(key string, val time.Time) {
	appendKV(&e.scratch, key, val.Format(logfmtTimeFormat))
}

func (e *logfmtEncoder) AddByteString(key string, val []byte) {
	appendKV(&e.scratch, key, string(val))
}

// AddBinary is arbitrary bytes, so base64-encode them (matching zap's JSON
// encoder) rather than emitting raw bytes into the line.
func (e *logfmtEncoder) AddBinary(key string, val []byte) {
	appendKV(&e.scratch, key, base64.StdEncoding.EncodeToString(val))
}

func (e *logfmtEncoder) AddComplex128(key string, val complex128) {
	appendKV(&e.scratch, key, fmt.Sprint(val))
}

func (e *logfmtEncoder) AddComplex64(key string, val complex64) {
	appendKV(&e.scratch, key, fmt.Sprint(val))
}

// AddObject/AddArray/AddReflected are not used by this codebase (it logs only
// flat scalars). They render a best-effort Go string under the caller's key so
// the key=value contract every other Add* honors still holds — a future caller
// of zap.Object("user", o) gets "user=…", not a hardcoded "object=". Switch to
// slog if structured nesting is ever needed.

func (e *logfmtEncoder) AddObject(key string, obj zapcore.ObjectMarshaler) error {
	appendKV(&e.scratch, key, fmt.Sprintf("%v", obj))
	return nil
}

func (e *logfmtEncoder) AddArray(key string, arr zapcore.ArrayMarshaler) error {
	appendKV(&e.scratch, key, fmt.Sprintf("%v", arr))
	return nil
}

func (e *logfmtEncoder) AddReflected(key string, val any) error {
	appendKV(&e.scratch, key, fmt.Sprint(val))
	return nil
}

// OpenNamespace is a no-op: logfmt is flat, so nested namespaces have no
// representation. Unused in this codebase.
func (e *logfmtEncoder) OpenNamespace(_ string) {}
