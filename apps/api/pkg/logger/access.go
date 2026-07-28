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

// accessLogEncoder renders an HTTP access-log record as a compact positional
// line for dev/staging:
//
//	2026-07-27T14:32:01.487Z INFO GET /api/v1/users/me 200 12ms 1234B rid=HkLm9xQ ip=127.0.0.1
//
// The always-present fields (method, path, status, duration, bytes) are shown
// positionally — no redundant key= prefix repeated on every line — while the
// identifiers that vary in presence keep key=value (rid=, ip=). It pulls those
// values by key from the structured Field list the access middleware emits, so
// production (JSON) and dev derive from the same fields with no drift: changing
// a field at the call site updates both formats.
//
// It embeds *logfmtEncoder only to inherit zapcore.Encoder's ObjectEncoder
// methods (none are exercised on the access path — EncodeEntry renders from the
// Field list directly); EncodeEntry and Clone are overridden below. It is
// deliberately not general-purpose: only the access-log middleware should log
// through it.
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

// EncodeEntry renders the access fields positionally. It looks the known fields
// up by key; any that are absent render as empty (e.g. a missing client_ip
// shows "ip="), which is harmless for an access line.
func (e *accessLogEncoder) EncodeEntry(ent zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) { //nolint:gocritic // signature is mandated by the zapcore.Encoder interface
	vals := make(map[string]string, len(fields))
	// Capture the raw status and duration so they can be colored by value below;
	// the display strings in vals ("12ms", "200") don't carry the magnitude or
	// class a color decision needs.
	var (
		status int
		dur    time.Duration
	)
	for i := range fields {
		f := fields[i]
		switch f.Key {
		case "status":
			if f.Type == zapcore.Int64Type {
				status = int(f.Integer)
			}
		case "duration":
			if f.Type == zapcore.DurationType {
				dur = time.Duration(f.Integer)
			}
		}
		vals[f.Key] = accessFieldString(f)
	}

	statusStr := vals["status"]
	if e.color {
		statusStr = colorize(statusStr, statusColor(status))
	}
	durStr := vals["duration"]
	if e.color {
		durStr = colorize(durStr, durationColor(dur))
	}

	var line bytes.Buffer
	line.WriteString(ent.Time.Format(logfmtTimeFormat))
	line.WriteByte(' ')
	line.WriteString(renderLevel(ent.Level, e.color))
	line.WriteByte(' ')
	line.WriteString(vals["method"])
	line.WriteByte(' ')
	line.WriteString(vals["path"])
	line.WriteByte(' ')
	line.WriteString(statusStr)
	line.WriteByte(' ')
	line.WriteString(durStr)
	line.WriteByte(' ')
	line.WriteString(vals["bytes"])
	line.WriteString("B rid=")
	line.WriteString(vals["request_id"])
	line.WriteString(" ip=")
	line.WriteString(vals["client_ip"])
	line.WriteByte('\n')

	out := e.pool.Get()
	out.AppendString(line.String())
	return out, nil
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
	default:
		return fmt.Sprint(f.Interface)
	}
}

// Access-log sampling (production only): within each tick the first N records
// pass through, then 1 in M thereafter, so a hot endpoint can't flood the log
// shipper. Tunable.
const (
	accessSampleTick       = time.Second
	accessSampleFirst      = 100
	accessSampleThereafter = 100
)

// NewAccessLogger builds the logger the HTTP access-log middleware writes
// through. dev/staging use the positional accessLogEncoder for a compact,
// human-readable line; production uses JSON and wraps the core in a sampler so a
// hot endpoint can't flood the log shipper. enabler is shared with the app
// logger (pass the *zap.AtomicLevel from logger.Initialize) so a runtime level
// change applies to both. The access logger carries no caller — an access line
// is identified by method/path, not a source location.
func NewAccessLogger(cfg *Config, enabler zapcore.LevelEnabler) (*zap.Logger, error) {
	return newAccessLoggerWith(cfg, zapcore.AddSync(os.Stdout), enabler)
}

func newAccessLoggerWith(cfg *Config, ws zapcore.WriteSyncer, enabler zapcore.LevelEnabler) (*zap.Logger, error) {
	encoderConfig := defaultEncoderConfig()

	var encoder zapcore.Encoder
	if cfg.Environment == envProduction {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoder = newAccessLogEncoder(&encoderConfig, cfg.Color)
	}

	core := zapcore.NewCore(encoder, ws, enabler)
	if cfg.Environment == envProduction {
		// Sample under flood: first N per tick, then 1 in M. The sampler buckets
		// by level, so all INFO access records share a counter — exactly the
		// flood protection the access stream needs.
		core = zapcore.NewSamplerWithOptions(core, accessSampleTick, accessSampleFirst, accessSampleThereafter)
	}

	return zap.New(core), nil
}
