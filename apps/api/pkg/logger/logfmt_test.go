package logger

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
)

// testEncoderConfig is a fresh EncoderConfig for the encoder unit tests. The
// encoders format time/level/duration themselves, so the hooks don't matter
// here — only the keys do.
func testEncoderConfig() *zapcore.EncoderConfig {
	cfg := defaultEncoderConfig()
	return &cfg
}

// testObject / testArray satisfy the marshaler interfaces so AddObject/AddArray
// can be exercised. Their bodies are irrelevant — the logfmt encoder renders
// them best-effort via fmt.Sprintf, never calling back in.
type testObject struct{}

func (testObject) MarshalLogObject(zapcore.ObjectEncoder) error { return nil }

type testArray struct{}

func (testArray) MarshalLogArray(zapcore.ArrayEncoder) error { return nil }

// TestLogfmtEncoder_AddScalars exercises every flat-scalar Add* method directly.
// Each must render "key=value" into scratch; this both pins the encoder's
// per-type formatting and lifts the Add* methods (otherwise untested) past the
// repo's 80% coverage target. The methods are called directly rather than via
// zap.Int8(...).AddTo, because zap normalizes int8/16/32 and uint8/16/32 to
// Int64/Uint64 at field-construction time and so never dispatches to the narrow
// methods.
func TestLogfmtEncoder_AddScalars(t *testing.T) {
	cases := []struct {
		name string
		add  func(e *logfmtEncoder)
		want string
	}{
		{"string", func(e *logfmtEncoder) { e.AddString("k", "v") }, "k=v"},
		{"int", func(e *logfmtEncoder) { e.AddInt("k", 42) }, "k=42"},
		{"int64", func(e *logfmtEncoder) { e.AddInt64("k", 64) }, "k=64"},
		{"int32", func(e *logfmtEncoder) { e.AddInt32("k", 32) }, "k=32"},
		{"int16", func(e *logfmtEncoder) { e.AddInt16("k", 16) }, "k=16"},
		{"int8", func(e *logfmtEncoder) { e.AddInt8("k", -8) }, "k=-8"},
		{"uint", func(e *logfmtEncoder) { e.AddUint("k", 7) }, "k=7"},
		{"uint64", func(e *logfmtEncoder) { e.AddUint64("k", 64) }, "k=64"},
		{"uint32", func(e *logfmtEncoder) { e.AddUint32("k", 32) }, "k=32"},
		{"uint16", func(e *logfmtEncoder) { e.AddUint16("k", 16) }, "k=16"},
		{"uint8", func(e *logfmtEncoder) { e.AddUint8("k", 8) }, "k=8"},
		{"uintptr", func(e *logfmtEncoder) { e.AddUintptr("k", 0x10) }, "k=16"},
		{"float64", func(e *logfmtEncoder) { e.AddFloat64("k", 3.5) }, "k=3.5"},
		{"float32", func(e *logfmtEncoder) { e.AddFloat32("k", 2.5) }, "k=2.5"},
		{"bool", func(e *logfmtEncoder) { e.AddBool("k", true) }, "k=true"},
		{"duration", func(e *logfmtEncoder) { e.AddDuration("k", 12*time.Millisecond) }, "k=12ms"},
		{"time", func(e *logfmtEncoder) { e.AddTime("k", time.Unix(0, 0).UTC()) }, "k=1970-01-01T00:00:00.000Z"},
		{"bytestring", func(e *logfmtEncoder) { e.AddByteString("k", []byte("raw")) }, "k=raw"},
		{"binary", func(e *logfmtEncoder) { e.AddBinary("k", []byte("abc")) }, "k=YWJj"}, // base64("abc")
		{"complex128", func(e *logfmtEncoder) { e.AddComplex128("k", 1+2i) }, "k=(1+2i)"},
		{"complex64", func(e *logfmtEncoder) { e.AddComplex64("k", 3+4i) }, "k=(3+4i)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newLogfmtEncoder(testEncoderConfig(), false)
			tc.add(e)
			assert.Equal(t, tc.want, e.scratch.String())
		})
	}
}

// TestLogfmtEncoder_AddObjectArrayPreserveKey guards the key=value contract:
// AddObject/AddArray previously discarded the caller's key and hardcoded
// "object"/"array", so zap.Object("user", o) would have emitted "object=". They
// now carry the key like every other Add*. AddReflected already did; OpenNamespace
// is a no-op on flat logfmt and must add nothing.
func TestLogfmtEncoder_AddObjectArrayPreserveKey(t *testing.T) {
	e := newLogfmtEncoder(testEncoderConfig(), false)

	require.NoError(t, e.AddObject("user", testObject{}))
	require.NoError(t, e.AddArray("tags", testArray{}))
	require.NoError(t, e.AddReflected("meta", map[string]int{"a": 1}))
	beforeNS := e.scratch.String()
	e.OpenNamespace("ns")

	out := e.scratch.String()
	assert.Contains(t, out, "user=", "AddObject must keep the caller's key")
	assert.NotContains(t, out, "object=", "AddObject must not hardcode its key")
	assert.Contains(t, out, "tags=", "AddArray must keep the caller's key")
	assert.NotContains(t, out, "array=", "AddArray must not hardcode its key")
	assert.Contains(t, out, "meta=", "AddReflected keeps the caller's key")
	assert.Equal(t, beforeNS, out, "OpenNamespace is a no-op on flat logfmt")
}

// TestLogfmtEncoder_CloneInheritsFormat clones a colored encoder and renders the
// same record on both; the output must match. Covers Clone (otherwise 0%).
func TestLogfmtEncoder_CloneInheritsFormat(t *testing.T) {
	e := newLogfmtEncoder(testEncoderConfig(), true)
	clone, ok := e.Clone().(*logfmtEncoder)
	require.True(t, ok, "Clone returns a *logfmtEncoder")
	assert.True(t, clone.color, "clone inherits the color flag")

	ent := zapcore.Entry{Time: time.Unix(0, 0).UTC(), Level: zapcore.InfoLevel, Message: "x"}
	a, err := e.EncodeEntry(ent, nil)
	require.NoError(t, err)
	b, err := clone.EncodeEntry(ent, nil)
	require.NoError(t, err)
	assert.Equal(t, a.String(), b.String())
}

// TestFormatDuration_AllUnits covers the ns / µs / ms / s branches.
func TestFormatDuration_AllUnits(t *testing.T) {
	assert.Equal(t, "500ns", formatDuration(500*time.Nanosecond))
	assert.Equal(t, "12µs", formatDuration(12*time.Microsecond))
	assert.Equal(t, "12ms", formatDuration(12*time.Millisecond))
	assert.Equal(t, "1.5s", formatDuration(1500*time.Millisecond))
	// Three digits are enough to read.
	assert.Equal(t, "1.23ms", formatDuration(1234567*time.Nanosecond))
	assert.Equal(t, "12.3ms", formatDuration(12345678*time.Nanosecond))
	assert.Equal(t, "123ms", formatDuration(123456789*time.Nanosecond))
	assert.Equal(t, "100s", formatDuration(100*time.Second), "zeros of a whole number stay")
}

// TestAppendQuotedString_Escapes covers the quote / backslash / \n / \r / \t
// escape branches (and, via the plain letters, the default pass-through).
// Raw-string expectations (backticks) keep the escape bytes unambiguous
// against Go's own string escaping.
func TestAppendQuotedString_Escapes(t *testing.T) {
	var b bytes.Buffer
	appendQuotedString(&b, "a\"b\\c\nd\re\tf")
	s := b.String()

	assert.True(t, s[0] == '"' && s[len(s)-1] == '"', "value is wrapped in quotes")
	assert.Contains(t, s, `\"`) // " escaped
	assert.Contains(t, s, `\\`) // \ escaped
	assert.Contains(t, s, `\n`) // newline escaped
	assert.Contains(t, s, `\r`) // CR escaped
	assert.Contains(t, s, `\t`) // tab escaped
	assert.Contains(t, s, "d")  // a plain byte between escapes survives
}

// TestAppendQuotedString_ControlCharacters: a logged value can't carry raw
// terminal control sequences (ESC, C1 CSI, DEL, NUL), while ordinary
// non-ASCII text and invalid UTF-8 pass through unchanged.
func TestAppendQuotedString_ControlCharacters(t *testing.T) {
	var b bytes.Buffer
	appendQuotedString(&b, "a\x1b[31mb\u009bc\x7fd\x00e")
	assert.Equal(t, `"a\u001b[31mb\u009bc\u007fd\u0000e"`, b.String())

	b.Reset()
	appendQuotedString(&b, "µs ü\xff")
	assert.Equal(t, "\"µs ü\xff\"", b.String())
}

// TestNeedsQuoting covers each byte that forces quoting plus the plain passthrough.
func TestNeedsQuoting(t *testing.T) {
	assert.True(t, needsQuoting(""), "empty is quoted")
	assert.True(t, needsQuoting("a b"), "space forces quoting")
	assert.True(t, needsQuoting("a=b"), "'=' forces quoting")
	assert.True(t, needsQuoting("a\x1bb"), "ESC forces quoting")
	assert.True(t, needsQuoting("a\u009bb"), "C1 CSI forces quoting")
	assert.False(t, needsQuoting("12µs"), "non-ASCII text doesn't")
	assert.True(t, needsQuoting("a\"b"), "quote forces quoting")
	assert.True(t, needsQuoting("a\tb"), "control byte forces quoting")
	assert.False(t, needsQuoting("plain"))
	assert.False(t, needsQuoting("127.0.0.1"))
}
