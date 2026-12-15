package slogc

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestSlogComponentLifecycle(t *testing.T) {
	comp := NewSlogComponent()
	if comp.ID() != "slog" {
		t.Fatalf("expected ID 'slog', got '%s'", comp.ID())
	}

	comp.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))

	comp.SetLogLevel("debug")
	if comp.opts.Level != slog.LevelDebug {
		t.Fatalf("expected LevelDebug, got %v", comp.opts.Level)
	}

	comp.SetLogLevel("info")
	if comp.opts.Level != slog.LevelInfo {
		t.Fatalf("expected LevelInfo, got %v", comp.opts.Level)
	}

	comp.SetLogLevel("warn")
	if comp.opts.Level != slog.LevelWarn {
		t.Fatalf("expected LevelWarn, got %v", comp.opts.Level)
	}

	comp.SetLogLevel("error")
	if comp.opts.Level != slog.LevelError {
		t.Fatalf("expected LevelError, got %v", comp.opts.Level)
	}

	comp.SetLogFormat("json")
	if comp.handler == nil {
		t.Fatal("expected non-nil handler after SetLogFormat(json)")
	}

	comp.SetLogFormat("text")
	if comp.handler == nil {
		t.Fatal("expected non-nil handler after SetLogFormat(text)")
	}

	if err := comp.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}

	if err := comp.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestParseLogLevel(t *testing.T) {
	tests := map[string]slog.Level{
		"debug": slog.LevelDebug, "INFO": slog.LevelInfo, " warn ": slog.LevelWarn,
		"warning": slog.LevelWarn, "Error": slog.LevelError,
	}
	for in, want := range tests {
		got, err := ParseLogLevel(in)
		if err != nil || got != want {
			t.Fatalf("ParseLogLevel(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"warm", "", "verbose"} {
		if _, err := ParseLogLevel(in); err == nil {
			t.Fatalf("ParseLogLevel(%q) expected error", in)
		}
	}
}

func TestActivateRejectsInvalidConfig(t *testing.T) {
	comp := NewSlogComponent()
	comp.logLevel, comp.logFormat = "warm", "json"
	if err := comp.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected error for invalid level")
	}

	comp = NewSlogComponent()
	comp.logLevel, comp.logFormat = "info", "xml"
	if err := comp.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected error for invalid format")
	}
}

func TestTraceHandlerAddsTraceAndRespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	comp := NewSlogComponent()
	comp.out = &buf
	comp.logLevel, comp.logFormat = "info", "json"
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	if err := comp.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}

	traceID, _ := trace.TraceIDFromHex("a1ce4db9242a23fdaef3dcc19399e0b7")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled,
	}))

	slog.DebugContext(ctx, "hidden")
	slog.InfoContext(ctx, "visible", "k", "v")

	out := buf.String()
	if strings.Contains(out, "hidden") {
		t.Fatalf("debug record must be filtered at info level: %s", out)
	}
	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &rec); err != nil {
		t.Fatalf("expected one JSON record, got %q: %v", out, err)
	}
	if rec["trace_id"] != traceID.String() || rec["span_id"] != spanID.String() || rec["k"] != "v" {
		t.Fatalf("unexpected record: %v", rec)
	}
}

func TestActivateAddSource(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	for _, addSource := range []bool{false, true} {
		var buf bytes.Buffer
		comp := NewSlogComponent()
		comp.out = &buf
		comp.logLevel, comp.logFormat, comp.addSource = "info", "json", addSource
		if err := comp.Activate(context.Background(), nil); err != nil {
			t.Fatalf("Activate error: %v", err)
		}
		slog.Info("hello")

		var rec map[string]any
		if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
			t.Fatalf("invalid JSON log %q: %v", buf.String(), err)
		}
		if _, ok := rec[slog.SourceKey]; ok != addSource {
			t.Fatalf("addSource=%v: source key present=%v in %s", addSource, ok, buf.String())
		}
	}
}
