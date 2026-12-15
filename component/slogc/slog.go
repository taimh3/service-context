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
func (s *slogComponent) SetLogLevel(l string) {
	level, _ := ParseLogLevel(l)
	s.opts.Level = level
}

// SetLogFormat builds the output handler: "text" or "json" (default).
func (s *slogComponent) SetLogFormat(f string) {
	var h slog.Handler
	if strings.EqualFold(strings.TrimSpace(f), "text") {
		h = slog.NewTextHandler(s.out, s.opts)
	} else {
		h = slog.NewJSONHandler(s.out, s.opts)
	}
	s.handler = NewTraceHandler(h)
}

func (s *slogComponent) ID() string {
	return s.id
}

func (s *slogComponent) InitFlags(fs *flag.FlagSet) {
	fs.StringVar(&s.logLevel, s.id+"-log-level", "debug", "Log level: debug | info | warn | error . Default: debug")
	fs.StringVar(&s.logFormat, s.id+"-log-format", "text", "Log format: json | text . Default: text")
	fs.BoolVar(&s.addSource, s.id+"-log-source", false, "Add source file:line to every log record. Default: false")
}

// Activate installs the logger as slog default.
// Register this component before otelc so OTLP log export is added on top of it.
func (s *slogComponent) Activate(_ context.Context, _ sctx.ServiceContext) error {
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

func (s *slogComponent) Stop(_ context.Context) error {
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
