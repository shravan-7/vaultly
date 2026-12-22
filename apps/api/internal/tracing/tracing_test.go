package tracing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"OTEL_SDK_DISABLED", "OTEL_TRACES_EXPORTER", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_SERVICE_NAME",
	} {
		t.Setenv(name, "")
	}
}

func TestEnabled(t *testing.T) {
	const endpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"
	cases := []struct {
		name string
		env  map[string]string
		want bool
		err  error
	}{
		{"off by default", nil, false, nil},
		{"an endpoint", map[string]string{endpoint: "http://otel:4318"}, true, nil},
		{"a traces endpoint", map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://otel:4318/v1/traces"}, true, nil},
		{"the exporter, at its default endpoint", map[string]string{"OTEL_TRACES_EXPORTER": "otlp"}, true, nil},
		{"disabled", map[string]string{endpoint: "http://otel:4318", "OTEL_SDK_DISABLED": "true"}, false, nil},
		{"no exporter", map[string]string{endpoint: "http://otel:4318", "OTEL_TRACES_EXPORTER": "none"}, false, nil},
		{"another exporter", map[string]string{"OTEL_TRACES_EXPORTER": "zipkin"}, false, errExporter},
		{"no scheme", map[string]string{endpoint: "otel-collector:4318"}, false, errEndpoint},
		{"no scheme, an address", map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "127.0.0.1:4318"}, false, errEndpoint},
		{"gRPC", map[string]string{endpoint: "http://otel:4317", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, false, errProtocol},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			on, err := Enabled()
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, on)
		})
	}
}

// Turned on by its variables, a span reaches the collector by the time stop
// returns.
func TestStart_SendsSpans(t *testing.T) {
	got := make(chan []byte, 1)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/v1/traces" {
			got <- body
		}
	}))
	defer collector.Close()
	clearEnv(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	stop, err := Start(context.Background(), "vaultly-test", "1.2.3", zap.NewNop())
	require.NoError(t, err)
	_, end := StartJob(context.Background(), "email:send")
	end(true)
	stop()

	body := string(<-got)
	assert.Contains(t, body, "vaultly-test")
	assert.Contains(t, body, "job email:send")
}

func TestQueries(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	query := func(ctx context.Context, sql string, err error) {
		ctx = Queries{}.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: sql, Args: []any{"ada@example.com"}})
		Queries{}.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: err})
	}

	// By itself: a loop polling for work. No trace.
	query(context.Background(), "SELECT 1", nil)
	require.Empty(t, spans.Ended())

	ctx, end := StartJob(context.Background(), "x")
	query(ctx, "-- name: GetUser :one\nSELECT * FROM users WHERE email = $1", pgx.ErrNoRows)
	query(ctx, "begin", nil)
	query(ctx, "-- name: AddUser :exec\nINSERT", &pgconn.PgError{Code: "23505", Message: "ada@example.com exists"})
	query(ctx, "-- name: AddVault :exec\nINSERT", errors.New("connection lost"))
	end(true)

	ended := spans.Ended()
	require.Len(t, ended, 5)
	job := ended[4].SpanContext()
	for i, want := range []struct {
		name string
		code codes.Code
	}{{"GetUser", codes.Unset}, {"BEGIN", codes.Unset}, {"AddUser", codes.Error}, {"AddVault", codes.Error}} {
		assert.Equal(t, want.name, ended[i].Name())
		assert.Equal(t, want.code, ended[i].Status().Code, want.name)
		assert.Equal(t, job.SpanID(), ended[i].Parent().SpanID())
		assert.Empty(t, ended[i].Status().Description)
		for _, a := range ended[i].Attributes() {
			assert.NotContains(t, a.Value.String(), "ada@")
		}
	}
}
