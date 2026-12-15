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

	sctx "github.com/taimaifika/service-context"
)

type config struct {
	logLevel  string
	logFormat string
	addSource bool
}

type slogComponent struct {
	id string

	*config

	handler slog.Handler
	opts    *slog.HandlerOptions
	out     io.Writer
}

func NewSlogComponent() *slogComponent {
	return &slogComponent{
		id:     "slog",
		config: new(config),
		opts:   &slog.HandlerOptions{},
		out:    os.Stdout,
	}
}

func (s *slogComponent) SetLogLevel(l string) {
	switch strings.ToUpper(l) {
	case slog.LevelInfo.String():
		s.opts.Level = slog.LevelInfo
	case slog.LevelWarn.String():
		s.opts.Level = slog.LevelWarn
	case slog.LevelError.String():
		s.opts.Level = slog.LevelError
	default:
		return slog.LevelDebug, fmt.Errorf("slogc: invalid log level %q (want debug | info | warn | error)", l)
	}
}

// SetLogLevel sets the level; unknown values fall back to debug.
// Activate validates the configured level and fails instead.
func (s *slogComponent) SetLogLevel(l string) {
	level, _ := ParseLogLevel(l)
	s.opts.Level = level
}

// SetLogFormat builds the output handler: "text" or "json" (default).
func (s *slogComponent) SetLogFormat(f string) {
	if strings.EqualFold(f, "text") {
		s.handler = slog.NewTextHandler(os.Stdout, s.opts)
	} else {
		h = slog.NewJSONHandler(s.out, s.opts)
	}
	s.handler = NewTraceHandler(h)
}

func (s *slogComponent) ID() string {
	return s.id
}

func (s *slogComponent) InitFlags() {
	flag.StringVar(&s.logLevel, s.id+"-log-level", "debug", "Log level: debug | info | warn | error  . Default: debug")
	flag.StringVar(&s.logFormat, s.id+"-log-format", "text", "Log format: json | text . Default: text")
	flag.BoolVar(&s.addSource, s.id+"-log-source", false, "Log source: true | false . Default: false")
}

// Activate installs the logger as slog default.
// Register this component before otelc so OTLP log export is added on top of it.
func (s *slogComponent) Activate(_ sctx.ServiceContext) error {
	// set log source
	s.opts.AddSource = s.addSource

	// set log level
	s.SetLogLevel(s.logLevel)

	format := strings.ToLower(strings.TrimSpace(s.logFormat))
	if format != "text" && format != "json" {
		return fmt.Errorf("slogc: invalid log format %q (want json | text)", s.logFormat)
	}

	s.opts.Level = level
	s.SetLogFormat(format)

	slog.SetDefault(slog.New(s.handler))
	return nil
}

func (s *slogComponent) Stop() error {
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
