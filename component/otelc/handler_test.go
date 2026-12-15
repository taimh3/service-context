package otelc

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestNormalizeProtocol(t *testing.T) {
	ok := map[string]string{
		"":                OtelProtocolGRPC,
		"grpc":            OtelProtocolGRPC,
		"GRPC":            OtelProtocolGRPC,
		"http":            OtelProtocolHTTP,
		"http/protobuf":   OtelProtocolHTTP,
		" HTTP/Protobuf ": OtelProtocolHTTP,
	}
	for in, want := range ok {
		got, err := normalizeProtocol(in)
		if err != nil || got != want {
			t.Fatalf("normalizeProtocol(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"http/json", "udp"} {
		if _, err := normalizeProtocol(in); err == nil {
			t.Fatalf("normalizeProtocol(%q) expected error", in)
		}
	}
}

func TestConfigureValidation(t *testing.T) {
	newOC := func() *Component {
		oc := New("otel")
		oc.serviceName = "svc"
		return oc
	}

	oc := newOC()
	oc.exporterOtlpProtocol = "http/protobuf"
	oc.exporterOtlpEndpoint = "https://collector.example.com"
	if err := oc.Configure(); err != nil {
		t.Fatalf("Configure() unexpected error: %v", err)
	}
	if oc.exporterOtlpProtocol != OtelProtocolHTTP {
		t.Fatalf("protocol = %q, want %q", oc.exporterOtlpProtocol, OtelProtocolHTTP)
	}
	if host, insecure := oc.getOtlpHTTPEndpointOptions(); host != "collector.example.com" || insecure {
		t.Fatalf("http endpoint = %q insecure=%v", host, insecure)
	}
	if oc.metricExportInterval != time.Minute || oc.tracesSamplerRatio != 1 {
		t.Fatalf("unexpected defaults: interval=%v ratio=%v", oc.metricExportInterval, oc.tracesSamplerRatio)
	}

	oc = newOC()
	oc.exporterOtlpProtocol = "http/json"
	if err := oc.Configure(); err == nil {
		t.Fatal("expected error for unsupported protocol")
	}

	oc = newOC()
	oc.tracesSamplerRatio = 1.5
	if err := oc.Configure(); err == nil {
		t.Fatal("expected error for sampler ratio > 1")
	}
}

func TestStopWhenDisabledDoesNotPanic(t *testing.T) {
	oc := New("otel")
	oc.isEnabled = false
	if err := oc.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate() error: %v", err)
	}
	if err := oc.Stop(context.Background()); err != nil {
		t.Fatalf("Stop() error: %v", err)
	}
}

func TestFanoutHandlerKeepsStdoutAndGatesLevel(t *testing.T) {
	var stdout, otlp bytes.Buffer
	base := slog.NewJSONHandler(&stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	exp := slog.NewJSONHandler(&otlp, &slog.HandlerOptions{Level: slog.LevelDebug}) // stands in for otelslog
	logger := slog.New(newFanoutHandler(base, &levelGateHandler{Handler: exp, gate: base})).With("svc", "x")

	logger.Debug("debug-msg")
	logger.Info("info-msg")

	for name, buf := range map[string]*bytes.Buffer{"stdout": &stdout, "otlp": &otlp} {
		out := buf.String()
		if strings.Contains(out, "debug-msg") {
			t.Fatalf("%s must not receive debug records: %s", name, out)
		}
		if !strings.Contains(out, "info-msg") || !strings.Contains(out, `"svc":"x"`) {
			t.Fatalf("%s missing info record or attrs: %s", name, out)
		}
	}
}

func TestBaseHandlerReplacesStdDefaultHandler(t *testing.T) {
	h := slog.Default().Handler()
	if fmt.Sprintf("%T", h) != "*slog.defaultHandler" {
		t.Skip("slog default handler already replaced by another test")
	}
	if got := baseHandler(h); got == h {
		t.Fatal("baseHandler must not wrap slog's built-in default handler")
	}

	custom := slog.NewTextHandler(&bytes.Buffer{}, nil)
	if got := baseHandler(custom); got != custom {
		t.Fatal("baseHandler must keep a custom handler")
	}

	// Sanity: the fan-out built on top of it handles records without deadlocking.
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = newFanoutHandler(baseHandler(h)).Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "x", 0))
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("fan-out handler deadlocked")
	}
}

func TestOptionsSurviveInitFlags(t *testing.T) {
	oc := New("otel", WithServiceName("svc"), WithEndpoint("collector:4317"), WithProtocol("http"))
	oc.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if oc.serviceName != "svc" || oc.exporterOtlpEndpoint != "collector:4317" || oc.exporterOtlpProtocol != "http" {
		t.Fatalf("options overwritten by flag defaults: %+v", oc.config)
	}
}
