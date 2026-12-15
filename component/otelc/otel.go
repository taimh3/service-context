package otelc

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutlog"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"

	sctx "github.com/taimaifika/service-context/v2"
)

// Default values for configuration.
const (
	OtelProtocolHTTP = "http"
	OtelProtocolGRPC = "grpc"

	OtelPrintToConsole = "console"

	defaultOtelEndpointHttp = "http://localhost:4318"
	defaultOtelEndpointGrpc = "http://localhost:4317"
	defaultNameService      = ""
	defaultVersion          = "1.0.0"
	defaultOtelProtocol     = OtelProtocolGRPC
	defaultIsEnabled        = true
	defaultEnvironment      = "development"
	defaultLanguage         = "go"
	defaultSamplerRatio     = 1.0
	defaultMetricInterval   = time.Minute
	defaultShutdownTimeout  = 5 * time.Second
)

type config struct {
	// on/off switch
	isEnabled bool

	// otel attributes
	serviceName    string
	serviceVersion string
	environment    string

	// otel exporter
	exporterOtlpEndpoint string
	exporterOtlpProtocol string

	// otel features
	isEnabledTrace  bool
	isEnabledMetric bool
	isEnabledLog    bool

	// tuning
	tracesSamplerRatio   float64
	metricExportInterval time.Duration
}

// Component sets up the global OpenTelemetry trace, metric and log providers.
// Flags for ID "otel": -otel-service-name, -otel-exporter-otlp-endpoint, ...
type Component struct {
	*config
	id string

	res      *resource.Resource
	shutdown func(context.Context) error
}

type Option func(*Component)

func WithServiceName(name string) Option {
	return func(oc *Component) {
		oc.serviceName = name
	}
}

func WithServiceVersion(version string) Option {
	return func(oc *Component) {
		oc.serviceVersion = version
	}
}

func WithEnvironment(env string) Option {
	return func(oc *Component) {
		oc.environment = env
	}
}

func WithEndpoint(endpoint string) Option {
	return func(oc *Component) {
		oc.exporterOtlpEndpoint = endpoint
	}
}

func WithProtocol(protocol string) Option {
	return func(oc *Component) {
		oc.exporterOtlpProtocol = protocol
	}
}

func New(id string, opts ...Option) *Component {
	oc := &Component{
		config: &config{
			isEnabled:            defaultIsEnabled,
			serviceName:          defaultNameService,
			serviceVersion:       defaultVersion,
			environment:          defaultEnvironment,
			exporterOtlpProtocol: defaultOtelProtocol,
			isEnabledTrace:       true,
			isEnabledMetric:      true,
			isEnabledLog:         true,
			tracesSamplerRatio:   defaultSamplerRatio,
			metricExportInterval: defaultMetricInterval,
		},
		id: id,
	}
	for _, opt := range opts {
		opt(oc)
	}
	return oc
}

func (oc *Component) ID() string {
	return oc.id
}

func (oc *Component) InitFlags(fs *flag.FlagSet) {
	p := oc.id
	fs.BoolVar(&oc.isEnabled, p+"-is-enabled", oc.isEnabled, "Enable otel service")

	// otel attributes
	// OTEL_SERVICE_NAME
	fs.StringVar(&oc.serviceName, p+"-service-name", oc.serviceName, "Service name (empty = the service context name)")
	// OTEL_SERVICE_VERSION
	fs.StringVar(&oc.serviceVersion, p+"-service-version", oc.serviceVersion, "The service version must be the same release, e.g. 1.0.0")
	// OTEL_ENVIRONMENT
	fs.StringVar(&oc.environment, p+"-environment", oc.environment, "The environment name, e.g. development, staging, and production")

	// otel exporter
	// OTEL_EXPORTER_OTLP_PROTOCOL
	fs.StringVar(&oc.exporterOtlpProtocol, p+"-exporter-otlp-protocol", oc.exporterOtlpProtocol, "Otel protocol: grpc | http | http/protobuf (http/protobuf = http)")
	// OTEL_EXPORTER_OTLP_ENDPOINT
	fs.StringVar(&oc.exporterOtlpEndpoint, p+"-exporter-otlp-endpoint", oc.exporterOtlpEndpoint, "Otel otlp endpoint, e.g. http://localhost:4317")

	// otel features
	fs.BoolVar(&oc.isEnabledTrace, p+"-is-enabled-trace", oc.isEnabledTrace, "Enable otel trace")
	fs.BoolVar(&oc.isEnabledMetric, p+"-is-enabled-metric", oc.isEnabledMetric, "Enable otel metric")
	fs.BoolVar(&oc.isEnabledLog, p+"-is-enabled-log", oc.isEnabledLog, "Enable otel log")

	// tuning
	fs.Float64Var(&oc.tracesSamplerRatio, p+"-traces-sampler-ratio", oc.tracesSamplerRatio, "Fraction of new traces to sample, 0..1 (parent-based)")
	fs.DurationVar(&oc.metricExportInterval, p+"-metric-export-interval", oc.metricExportInterval, "Metric export interval, e.g. 60s")
}

func (oc *Component) Activate(ctx context.Context, sv sctx.ServiceContext) error {
	// otel is not enabled
	if !oc.isEnabled {
		return nil
	}

	// If serviceName is not set from flag/env, fallback to ServiceContext name
	if oc.serviceName == "" && sv != nil && sv.GetName() != "" {
		oc.serviceName = sv.GetName()
	}

	// load config
	if err := oc.Configure(); err != nil {
		return err
	}

	// setup otel sdk
	shutdown, err := oc.setupOTelSdk(ctx)
	if err != nil {
		return err
	}
	oc.shutdown = shutdown

	return nil
}

// Stop flushes and shuts down the providers. It is a no-op when otel is disabled.
func (oc *Component) Stop(ctx context.Context) error {
	if oc.shutdown == nil {
		return nil
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultShutdownTimeout)
		defer cancel()
	}
	return oc.shutdown(ctx)
}

// Configure configures the service.
func (oc *Component) Configure() error {
	// Check if the servicename is empty
	if oc.serviceName == "" {
		return errors.New("otel service name is empty")
	}

	// Check if the serviceVersion is empty
	if oc.serviceVersion == "" {
		oc.serviceVersion = defaultVersion
	}

	protocol, err := normalizeProtocol(oc.exporterOtlpProtocol)
	if err != nil {
		return err
	}
	oc.exporterOtlpProtocol = protocol

	if oc.tracesSamplerRatio < 0 || oc.tracesSamplerRatio > 1 {
		return fmt.Errorf("otel traces sampler ratio must be within [0, 1], got %v", oc.tracesSamplerRatio)
	}

	if oc.metricExportInterval <= 0 {
		oc.metricExportInterval = defaultMetricInterval
	}

	// Check if the exporterOtlpEndpoint is empty
	if oc.exporterOtlpEndpoint == "" {
		if oc.exporterOtlpProtocol == OtelProtocolGRPC {
			oc.exporterOtlpEndpoint = defaultOtelEndpointGrpc
		} else {
			oc.exporterOtlpEndpoint = defaultOtelEndpointHttp
		}
	} else if oc.exporterOtlpEndpoint != OtelPrintToConsole && !strings.HasPrefix(oc.exporterOtlpEndpoint, "http://") && !strings.HasPrefix(oc.exporterOtlpEndpoint, "https://") {
		oc.exporterOtlpEndpoint = "http://" + oc.exporterOtlpEndpoint
	}

	return nil
}

// normalizeProtocol maps the OTLP protocol, including the standard
// OTEL_EXPORTER_OTLP_PROTOCOL values, to OtelProtocolHTTP or OtelProtocolGRPC.
func normalizeProtocol(p string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "", OtelProtocolGRPC:
		return OtelProtocolGRPC, nil
	case OtelProtocolHTTP, "http/protobuf":
		return OtelProtocolHTTP, nil
	default:
		return "", fmt.Errorf("unsupported otel exporter protocol %q (want grpc | http | http/protobuf)", p)
	}
}

// setupOTelSdk bootstraps the OpenTelemetry pipeline.
// If it does not return an error, make sure to call shutdown for proper cleanup.
func (oc *Component) setupOTelSdk(ctx context.Context) (shutdown func(context.Context) error, err error) {
	var shutdownFuncs []func(context.Context) error

	// shutdown calls cleanup functions registered via shutdownFuncs.
	// The errors from the calls are joined.
	// Each registered cleanup will be invoked once.
	shutdown = func(ctx context.Context) error {
		var err error
		for _, fn := range shutdownFuncs {
			err = errors.Join(err, fn(ctx))
		}
		shutdownFuncs = nil
		return err
	}

	// handleErr calls shutdown for cleanup and makes sure that all errors are returned.
	handleErr := func(inErr error) {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultShutdownTimeout)
		defer cancel()
		err = errors.Join(inErr, shutdown(cleanCtx))
	}

	oc.res = oc.newResource()

	// Set up propagator.
	prop := newPropagator()
	otel.SetTextMapPropagator(prop)

	// Set up trace provider.
	if oc.isEnabledTrace {
		tracerProvider, providerErr := oc.newTraceProvider(ctx)
		if providerErr != nil {
			handleErr(providerErr)
			return
		}
		shutdownFuncs = append(shutdownFuncs, tracerProvider.Shutdown)
		otel.SetTracerProvider(tracerProvider)
	}

	// Set up meter provider.
	if oc.isEnabledMetric {
		meterProvider, providerErr := oc.newMeterProvider(ctx)
		if providerErr != nil {
			handleErr(providerErr)
			return
		}
		shutdownFuncs = append(shutdownFuncs, meterProvider.Shutdown)
		otel.SetMeterProvider(meterProvider)
	}

	// Set up logger provider.
	if oc.isEnabledLog {
		loggerProvider, providerErr := oc.newLoggerProvider(ctx)
		if providerErr != nil {
			handleErr(providerErr)
			return
		}
		shutdownFuncs = append(shutdownFuncs, loggerProvider.Shutdown)
		global.SetLoggerProvider(loggerProvider)

		if oc.isOtlpProtocolEnabled() {
			// Keep the current default handler (e.g. slogc stdout) and also
			// export to OTLP, gated by the same level.
			base := baseHandler(slog.Default().Handler())
			otlp := otelslog.NewHandler(oc.serviceName, otelslog.WithLoggerProvider(loggerProvider))
			slog.SetDefault(slog.New(newFanoutHandler(base, &levelGateHandler{Handler: otlp, gate: base})))
			slog.Info("Using OTLP log exporter (stdout logging kept)")
		}
	}
	return
}

// newPropagator creates a new propagator.
func newPropagator() propagation.TextMapPropagator {
	return propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)
}

// newTraceProvider creates a new trace provider.
func (oc *Component) newTraceProvider(ctx context.Context) (*trace.TracerProvider, error) {
	var traceExporter trace.SpanExporter

	if oc.isOtlpProtocolEnabled() {
		// Exporter to otlp
		otlpTraceExporter, err := oc.newOtlpTraceExporter(ctx)
		if err != nil {
			return nil, err
		}
		traceExporter = otlpTraceExporter
	} else {
		// Exporter to stdout
		stdoutTraceExporter, err := stdouttrace.New(
			stdouttrace.WithPrettyPrint(),
		)
		if err != nil {
			return nil, err
		}
		traceExporter = stdoutTraceExporter
	}

	traceProvider := trace.NewTracerProvider(
		trace.WithBatcher(traceExporter),
		trace.WithSampler(trace.ParentBased(trace.TraceIDRatioBased(oc.tracesSamplerRatio))),
		trace.WithResource(oc.res),
	)
	return traceProvider, nil
}

func (oc *Component) getOtlpHTTPEndpointOptions() (endpoint string, insecure bool) {
	ep := oc.exporterOtlpEndpoint
	if strings.HasPrefix(ep, "https://") {
		return strings.TrimSuffix(strings.TrimPrefix(ep, "https://"), "/"), false
	}
	if strings.HasPrefix(ep, "http://") {
		return strings.TrimSuffix(strings.TrimPrefix(ep, "http://"), "/"), true
	}
	return strings.TrimSuffix(ep, "/"), strings.Contains(ep, "localhost") || strings.Contains(ep, "127.0.0.1")
}

func (oc *Component) getOtlpGRPCEndpointOptions() (endpoint string, insecure bool) {
	ep := oc.exporterOtlpEndpoint
	if strings.HasPrefix(ep, "https://") {
		return strings.TrimSuffix(strings.TrimPrefix(ep, "https://"), "/"), false
	}
	if strings.HasPrefix(ep, "http://") {
		return strings.TrimSuffix(strings.TrimPrefix(ep, "http://"), "/"), true
	}
	return strings.TrimSuffix(ep, "/"), true
}

// newOtlpTraceExporter creates a new OTLP trace exporter. (gRPC or HTTP)
func (oc *Component) newOtlpTraceExporter(ctx context.Context) (trace.SpanExporter, error) {
	if oc.exporterOtlpProtocol == OtelProtocolHTTP {
		host, isInsecure := oc.getOtlpHTTPEndpointOptions()
		opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(host)}
		if isInsecure {
			opts = append(opts, otlptracehttp.WithInsecure())
		}
		return otlptracehttp.New(ctx, opts...)
	}

	host, isInsecure := oc.getOtlpGRPCEndpointOptions()
	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(host)}
	if isInsecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	return otlptracegrpc.New(ctx, opts...)
}

// newResource creates a new resource with service.name and service.namespace.
func (oc *Component) newResource() *resource.Resource {
	res, err := resource.Merge(
		resource.Default(),
		resource.NewSchemaless(
			semconv.ServiceNameKey.String(oc.serviceName),
			semconv.ServiceVersionKey.String(oc.serviceVersion),
			semconv.DeploymentEnvironmentKey.String(oc.environment),
			semconv.TelemetrySDKLanguageGo.Key.String(defaultLanguage),
			semconv.TelemetrySDKVersionKey.String(otel.Version()),
		),
	)
	if err != nil {
		slog.Error("failed to merge resource attributes", slog.Any("error", err))
		return resource.NewSchemaless(
			semconv.ServiceNameKey.String(oc.serviceName),
			semconv.ServiceVersionKey.String(oc.serviceVersion),
			semconv.DeploymentEnvironmentKey.String(oc.environment),
		)
	}
	return res
}

// newMeterProvider creates a new meter provider.
func (oc *Component) newMeterProvider(ctx context.Context) (*metric.MeterProvider, error) {
	var metricExporter metric.Exporter
	if oc.isOtlpProtocolEnabled() {
		// Exporter to otlp
		otlpMetricExporter, err := oc.newOtlpMetricExporter(ctx)
		if err != nil {
			return nil, err
		}
		metricExporter = otlpMetricExporter
	} else {
		// Exporter to stdout
		stdoutMetricExporter, err := stdoutmetric.New()
		if err != nil {
			return nil, err
		}
		metricExporter = stdoutMetricExporter
	}

	meterProvider := metric.NewMeterProvider(
		metric.WithReader(metric.NewPeriodicReader(metricExporter,
			metric.WithInterval(oc.metricExportInterval))),
		metric.WithResource(oc.res),
	)
	return meterProvider, nil
}

// newOtlpMetricExporter creates a new OTLP metric exporter. (gRPC or HTTP)
func (oc *Component) newOtlpMetricExporter(ctx context.Context) (metric.Exporter, error) {
	if oc.exporterOtlpProtocol == OtelProtocolHTTP {
		host, isInsecure := oc.getOtlpHTTPEndpointOptions()
		opts := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpoint(host)}
		if isInsecure {
			opts = append(opts, otlpmetrichttp.WithInsecure())
		}
		return otlpmetrichttp.New(ctx, opts...)
	}

	host, isInsecure := oc.getOtlpGRPCEndpointOptions()
	opts := []otlpmetricgrpc.Option{otlpmetricgrpc.WithEndpoint(host)}
	if isInsecure {
		opts = append(opts, otlpmetricgrpc.WithInsecure())
	}
	return otlpmetricgrpc.New(ctx, opts...)
}

// newLoggerProvider creates a new logger provider.
func (oc *Component) newLoggerProvider(ctx context.Context) (*log.LoggerProvider, error) {
	var logExporter log.Exporter
	if oc.isOtlpProtocolEnabled() {
		// Exporter to otlp
		otlpLogExporter, err := oc.newOtlpLogExporter(ctx)
		if err != nil {
			return nil, err
		}
		logExporter = otlpLogExporter
	} else {
		// Exporter to stdout
		stdoutLogExporter, err := stdoutlog.New()
		if err != nil {
			return nil, err
		}
		logExporter = stdoutLogExporter
	}

	loggerProvider := log.NewLoggerProvider(
		log.WithProcessor(log.NewBatchProcessor(logExporter)),
		log.WithResource(oc.res),
	)

	return loggerProvider, nil
}

// newOtlpLogExporter creates a new OTLP log exporter. (gRPC or HTTP)
func (oc *Component) newOtlpLogExporter(ctx context.Context) (log.Exporter, error) {
	if oc.exporterOtlpProtocol == OtelProtocolHTTP {
		host, isInsecure := oc.getOtlpHTTPEndpointOptions()
		opts := []otlploghttp.Option{otlploghttp.WithEndpoint(host)}
		if isInsecure {
			opts = append(opts, otlploghttp.WithInsecure())
		}
		return otlploghttp.New(ctx, opts...)
	}

	host, isInsecure := oc.getOtlpGRPCEndpointOptions()
	opts := []otlploggrpc.Option{otlploggrpc.WithEndpoint(host)}
	if isInsecure {
		opts = append(opts, otlploggrpc.WithInsecure())
	}
	return otlploggrpc.New(ctx, opts...)
}

// IsOtlpProtocolEnabled returns true if the otlp protocol is enabled.
func (oc *Component) isOtlpProtocolEnabled() bool {
	return oc.exporterOtlpEndpoint != OtelPrintToConsole
}

// baseHandler returns h unless it is slog's built-in default handler. That
// handler writes through the log package, which slog.SetDefault redirects back
// into slog, so wrapping it would loop; use a stdout text handler instead.
func baseHandler(h slog.Handler) slog.Handler {
	if fmt.Sprintf("%T", h) == "*slog.defaultHandler" {
		return slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	return h
}
