package slogc

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"go.opentelemetry.io/otel/trace"

	sctx "github.com/taimaifika/service-context/v2"
)

type config struct {
	logLevel  string
	logFormat string
	addSource bool
}

// Component installs a slog default logger (text or JSON) that adds
// trace_id/span_id. Flags for ID "slog": -slog-log-level, -slog-log-format,
// -slog-log-source.
type Component struct {
	id string

	*config

	handler slog.Handler
	opts    *slog.HandlerOptions
	out     io.Writer
}

type Option func(*Component)

// WithLevel sets the default level: debug | info | warn | error.
func WithLevel(level string) Option { return func(s *Component) { s.logLevel = level } }

// WithFormat sets the default format: text | json.
func WithFormat(format string) Option { return func(s *Component) { s.logFormat = format } }

// WithSource adds source file:line to records by default.
func WithSource(enable bool) Option { return func(s *Component) { s.addSource = enable } }

// WithOutput writes logs to w instead of stdout.
func WithOutput(w io.Writer) Option { return func(s *Component) { s.out = w } }

func New(id string, opts ...Option) *Component {
	s := &Component{
		id:     id,
		config: &config{logLevel: "debug", logFormat: "text"},
		opts:   &slog.HandlerOptions{},
		out:    os.Stdout,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ParseLogLevel parses debug | info | warn (warning) | error, case-insensitively.
func ParseLogLevel(l string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(l)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelDebug, fmt.Errorf("slogc: invalid log level %q (want debug | info | warn | error)", l)
	}
}

// SetLogLevel sets the level; unknown values fall back to debug.
// Activate validates the configured level and fails instead.
func (s *Component) SetLogLevel(l string) {
	level, _ := ParseLogLevel(l)
	s.opts.Level = level
}

// SetLogFormat builds the output handler: "text" or "json" (default).
func (s *Component) SetLogFormat(f string) {
	var h slog.Handler
	if strings.EqualFold(strings.TrimSpace(f), "text") {
		h = slog.NewTextHandler(s.out, s.opts)
	} else {
		h = slog.NewJSONHandler(s.out, s.opts)
	}
	s.handler = NewTraceHandler(h)
}

func (s *Component) ID() string {
	return s.id
}

func (s *Component) InitFlags(fs *flag.FlagSet) {
	fs.StringVar(&s.logLevel, s.id+"-log-level", s.logLevel, "Log level: debug | info | warn | error")
	fs.StringVar(&s.logFormat, s.id+"-log-format", s.logFormat, "Log format: json | text")
	fs.BoolVar(&s.addSource, s.id+"-log-source", s.addSource, "Add source file:line to every log record.")
}

// Activate installs the logger as slog default.
// Register this component before otelc so OTLP log export is added on top of it.
func (s *Component) Activate(_ context.Context, _ sctx.ServiceContext) error {
	level, err := ParseLogLevel(s.logLevel)
	if err != nil {
		return err
	}

	format := strings.ToLower(strings.TrimSpace(s.logFormat))
	if format != "text" && format != "json" {
		return fmt.Errorf("slogc: invalid log format %q (want json | text)", s.logFormat)
	}

	s.opts.Level = level
	s.opts.AddSource = s.addSource
	s.SetLogFormat(format)

	slog.SetDefault(slog.New(s.handler))
	return nil
}

func (s *Component) Stop(_ context.Context) error {
	return nil
}

// traceHandler adds trace_id and span_id of the active span in ctx to every
// record, so stdout logs can be correlated with traces.
type traceHandler struct {
	slog.Handler
}

// NewTraceHandler wraps h to add trace_id/span_id from the record context.
func NewTraceHandler(h slog.Handler) slog.Handler {
	return &traceHandler{Handler: h}
}

func (h *traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r = r.Clone()
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, r)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithGroup(name)}
}
