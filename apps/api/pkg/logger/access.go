package logger

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"
)

// Access-field keys emitted by the HTTP access-log middleware and rendered by
// the dev accessLogEncoder. Defined once here so the producer (router.accessLog)
// and the consumer (this encoder) share a single source of truth: a rename at
// one site can't silently drift the dev positional line away from prod JSON
// (e.g. request_id → req_id would otherwise empty the dev "rid=" tail while prod
// JSON kept the new key, with no test linking the two).
const (
	AccessFieldMethod    = "method"
	AccessFieldPath      = "path"
	AccessFieldStatus    = "status"
	AccessFieldBytes     = "bytes"
	AccessFieldDuration  = "duration"
	AccessFieldRequestID = "request_id"
	AccessFieldClientIP  = "client_ip"
	accessFieldError     = "error" // zap.Error's: why a 5xx was answered
)

// accessLogEncoder writes a request as a line for a person, in development:
//
//	14:32:01.487 INFO  200   12.3ms GET    /api/v1/users/me  1234B ip=127.0.0.1 rid=HkLm9xQ
//
// What's looked for first comes first, and in columns, as the path's length
// varies. The values come by key from the fields the access middleware logs,
// which production writes as JSON.
//
// It embeds *logfmtEncoder only for zapcore.Encoder's ObjectEncoder methods,
// which it doesn't use. Only the access middleware should log through it.
type accessLogEncoder struct {
	*logfmtEncoder
}

func newAccessLogEncoder(cfg *zapcore.EncoderConfig, color bool) *accessLogEncoder {
	return &accessLogEncoder{logfmtEncoder: newLogfmtEncoder(cfg, color)}
}

// Clone returns another *accessLogEncoder so zap's Clone dispatch keeps this
// EncodeEntry. (An inherited Clone would yield a bare *logfmtEncoder and lose
// the positional rendering.) Zap calls Clone only for logger.With, which the
// access logger does not use.
func (e *accessLogEncoder) Clone() zapcore.Encoder {
	return &accessLogEncoder{logfmtEncoder: newLogfmtEncoder(e.cfg, e.color)}
}

// EncodeEntry renders the access fields by position. A missing one is empty.
func (e *accessLogEncoder) EncodeEntry(ent zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) { //nolint:gocritic // signature is mandated by the zapcore.Encoder interface
	vals := make(map[string]string, len(fields))
	// The colors depend on the values, not on how they're written.
	var (
		status int
		dur    time.Duration
	)
	for i := range fields {
		f := fields[i]
		switch f.Key {
		case AccessFieldStatus:
			if f.Type == zapcore.Int64Type {
				status = int(f.Integer)
			}
		case AccessFieldDuration:
			if f.Type == zapcore.DurationType {
				dur = time.Duration(f.Integer)
			}
		}
		vals[f.Key] = accessFieldString(f)
	}

	statusStr := vals[AccessFieldStatus]
	durStr := fmt.Sprintf("%8s", vals[AccessFieldDuration])
	if e.color {
		statusStr = colorize(statusStr, statusColor(status))
		durStr = colorize(durStr, durationColor(dur))
	}

	// Method, path, request ID and client IP come from the request (the path
	// percent-decoded, the request ID from a header), so they're quoted and
	// escaped like any logfmt value when they hold a space, quote or control
	// character: one request is one line, with no terminal escapes.
	var line, method, tail bytes.Buffer
	writePrefix(&line, &ent, e.color)
	line.WriteString(statusStr)
	line.WriteByte(' ')
	line.WriteString(durStr)
	line.WriteByte(' ')
	appendAccessValue(&method, vals[AccessFieldMethod])
	fmt.Fprintf(&line, "%-6s ", method.String())
	appendAccessValue(&line, vals[AccessFieldPath])
	line.WriteString("  ")

	tail.WriteString(vals[AccessFieldBytes])
	tail.WriteString("B ip=")
	appendAccessValue(&tail, vals[AccessFieldClientIP])
	tail.WriteString(" rid=")
	appendAccessValue(&tail, vals[AccessFieldRequestID])
	line.WriteString(dim(tail.String(), e.color))
	if cause := vals[accessFieldError]; cause != "" {
		line.WriteString(" error=")
		appendValue(&line, cause)
	}
	line.WriteByte('\n')

	return flushLine(e.pool, &line)
}

// appendAccessValue writes a request-derived access field: as is when plain,
// quoted and escaped otherwise, and nothing when empty (a missing field reads
// "ip=", not `ip=""`).
func appendAccessValue(w *bytes.Buffer, s string) {
	if s == "" {
		return
	}
	appendValue(w, s)
}

// accessFieldString renders one access field's value to its display string. The
// access middleware logs only String/Int/Duration fields; the default covers any
// other type defensively.
func accessFieldString(f zapcore.Field) string {
	switch f.Type {
	case zapcore.StringType:
		return f.String
	case zapcore.Int64Type:
		return strconv.FormatInt(f.Integer, 10)
	case zapcore.DurationType:
		return formatDuration(time.Duration(f.Integer))
	case zapcore.ErrorType:
		if err, ok := f.Interface.(error); ok {
			return err.Error()
		}
		return ""
	default:
		return fmt.Sprint(f.Interface)
	}
}

// Access-log sampling (not in development): within each tick the first N records
// pass through, then 1 in M thereafter, so a hot endpoint can't flood the log
// shipper. Tunable.
const (
	accessSampleTick       = time.Second
	accessSampleFirst      = 100
	accessSampleThereafter = 100
)

// NewAccessLogger builds the logger the HTTP access-log middleware writes
// through. Development gets accessLogEncoder's lines; staging and production get
// JSON, sampled so a hot endpoint can't flood the log shipper. enabler is shared with the app
// logger (pass the *zap.AtomicLevel from logger.Initialize) so a runtime level
// change applies to both. The access logger carries no caller — an access line
// is identified by method/path, not a source location.
func NewAccessLogger(cfg *Config, enabler zapcore.LevelEnabler) (*zap.Logger, error) {
	return newAccessLoggerWith(cfg, zapcore.AddSync(os.Stdout), enabler)
}

func newAccessLoggerWith(cfg *Config, ws zapcore.WriteSyncer, enabler zapcore.LevelEnabler) (*zap.Logger, error) {
	encoderConfig := defaultEncoderConfig()

	var encoder zapcore.Encoder
	if cfg.readable() {
		encoder = newAccessLogEncoder(&encoderConfig, cfg.Color)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	core := zapcore.NewCore(encoder, ws, enabler)
	if !cfg.readable() {
		// Sample under flood: first N per tick, then 1 in M. Records of one
		// level share a counter. Not errors: a server's faults are few, or
		// all worth seeing.
		below := zapcore.NewCore(encoder, ws, zap.LevelEnablerFunc(func(l zapcore.Level) bool {
			return l < zapcore.ErrorLevel && enabler.Enabled(l)
		}))
		errs := zapcore.NewCore(encoder, ws, zap.LevelEnablerFunc(func(l zapcore.Level) bool {
			return l >= zapcore.ErrorLevel && enabler.Enabled(l)
		}))
		core = zapcore.NewTee(zapcore.NewSamplerWithOptions(below, accessSampleTick, accessSampleFirst, accessSampleThereafter), errs)
	}

	return zap.New(core), nil
}
