// Package tracing sends OpenTelemetry traces of requests, jobs and database
// queries, when the operator turns it on with the standard OTEL_* variables
// (Slice 11.1, ADR-078). Spans carry names of kinds of things and never a
// path, a query's values or a person: traces leave the instance.
package tracing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

const scopeName = "github.com/shravan-7/vaultly"

// flushFor is how long Stop waits for the last spans to be sent.
const flushFor = 5 * time.Second

var (
	errExporter = errors.New("OTEL_TRACES_EXPORTER must be otlp or none")
	errEndpoint = errors.New("must be an http(s) URL, e.g. http://otel-collector:4318")
	errProtocol = errors.New("OTEL_EXPORTER_OTLP_PROTOCOL must be http/protobuf (the collector's port 4318, not gRPC's 4317)")
)

// Where traces go: the first is used if it's set.
const (
	envTracesEndpoint = "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"
	envEndpoint       = "OTEL_EXPORTER_OTLP_ENDPOINT"
)

// Enabled reports whether the environment asks for traces: an OTLP endpoint
// or OTEL_TRACES_EXPORTER=otlp, unless OTEL_SDK_DISABLED or
// OTEL_TRACES_EXPORTER=none says no. It fails on a setting Vaultly doesn't
// support rather than send nothing in silence.
func Enabled() (bool, error) {
	if strings.EqualFold(os.Getenv("OTEL_SDK_DISABLED"), "true") {
		return false, nil
	}
	exporter := os.Getenv("OTEL_TRACES_EXPORTER")
	switch exporter {
	case "none":
		return false, nil
	case "", "otlp":
	default:
		return false, fmt.Errorf("%w, not %q", errExporter, exporter)
	}
	if exporter == "" && os.Getenv(envEndpoint) == "" && os.Getenv(envTracesEndpoint) == "" {
		return false, nil
	}
	if err := checkOTLP(); err != nil {
		return false, err
	}
	return true, nil
}

// checkOTLP refuses endpoint and protocol settings that would send nothing.
func checkOTLP() error {
	for _, name := range []string{envEndpoint, envTracesEndpoint} {
		if v := os.Getenv(name); v != "" && !validEndpoint(v) {
			return fmt.Errorf("%s: %w", name, errEndpoint)
		}
	}
	protocol := os.Getenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL")
	if protocol == "" {
		protocol = os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL")
	}
	if protocol != "" && protocol != "http/protobuf" {
		return fmt.Errorf("%w, not %q", errProtocol, protocol)
	}
	return nil
}

// validEndpoint reports an http(s) URL with a host. The exporter takes
// "collector:4318" too, and then sends somewhere else.
func validEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// Start turns tracing on for this process if the environment asks for it.
// The exporter and the SDK read the other OTEL_* variables themselves:
// endpoint, headers, certificate, sampler, batching. service names the
// process unless OTEL_SERVICE_NAME does. stop sends what's left.
func Start(ctx context.Context, service, version string, log *zap.Logger) (stop func(), err error) {
	on, err := Enabled()
	if err != nil {
		return nil, err
	}
	if !on {
		return func() {}, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("trace exporter: %w", err)
	}
	// Later sources win: the environment's name and attributes over ours.
	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(attribute.String("service.name", service), attribute.String("service.version", version)),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, fmt.Errorf("OTEL_RESOURCE_ATTRIBUTES: %w", err)
	}
	// A collector that's down is logged, and otherwise costs nothing.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(e error) { log.Warn("tracing", zap.Error(e)) }))
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(res))
	otel.SetTracerProvider(provider)
	log.Info("tracing on", zap.String("service", service))
	return func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushFor)
		defer cancel()
		if stopErr := provider.Shutdown(flushCtx); stopErr != nil {
			log.Warn("stop tracing", zap.Error(stopErr))
		}
	}, nil
}

func tracer() trace.Tracer { return otel.Tracer(scopeName) }

// ID is the id of the trace ctx is in, or "" without one.
func ID(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsSampled() {
		return ""
	}
	return sc.TraceID().String()
}

// StartRequest starts a request's trace. The route isn't known until it's
// been routed, so end takes it. A caller's own trace (traceparent) is linked
// to, not continued: anyone on the internet can send one, and continuing it
// would let them choose what is sampled and under which id.
func StartRequest(ctx context.Context, header http.Header, method string) (traced context.Context, end func(method, route string, status int)) {
	opts := []trace.SpanStartOption{trace.WithSpanKind(trace.SpanKindServer), trace.WithNewRoot()}
	remote := propagation.TraceContext{}.Extract(context.Background(), propagation.HeaderCarrier(header))
	if sc := trace.SpanContextFromContext(remote); sc.IsValid() {
		opts = append(opts, trace.WithLinks(trace.Link{SpanContext: sc}))
	}
	ctx, span := tracer().Start(ctx, method, opts...)
	return ctx, func(method, route string, status int) {
		span.SetName(method + " " + route)
		span.SetAttributes(
			attribute.String("http.request.method", method),
			attribute.String("http.route", route),
			attribute.Int("http.response.status_code", status),
		)
		if status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}
}

// StartJob starts a background job's trace.
func StartJob(ctx context.Context, job string) (traced context.Context, end func(ok bool)) {
	ctx, span := tracer().Start(ctx, "job "+job, trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq"), attribute.String("vaultly.job", job)))
	return ctx, func(ok bool) {
		if !ok {
			// Not the error's text: it may quote an address or a label.
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}
}
