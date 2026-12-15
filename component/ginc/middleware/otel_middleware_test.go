package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	sctx "github.com/taimaifika/service-context/v2"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func newTracedRouter(t *testing.T) (*gin.Engine, *tracetest.InMemoryExporter, *bytes.Buffer) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	t.Cleanup(func() { _ = tp.Shutdown(t.Context()) })

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	r := gin.New()
	r.Use(
		otelgin.Middleware("test", otelgin.WithTracerProvider(tp)),
		Recovery(sctx.NewServiceContext(sctx.WithName("test"))),
		Logger(),
	)
	return r, exp, &logs
}

func TestRecoveryInsideOtelginMarksRequestSpan(t *testing.T) {
	r, exp, logs := newTracedRouter(t)
	r.GET("/boom", func(c *gin.Context) { panic("kaboom") })

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}

	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("expected a single request span, got %d", len(spans))
	}
	span := spans[0]
	if span.Status.Code != codes.Error {
		t.Fatalf("span status = %v, want Error", span.Status.Code)
	}
	if len(span.Events) == 0 || span.Events[0].Name != "exception" {
		t.Fatalf("expected an exception event, got %+v", span.Events)
	}
	for _, kv := range span.Attributes {
		if strings.Contains(kv.Value.Emit(), "secret-token") {
			t.Fatalf("span attribute %s leaks the Authorization header", kv.Key)
		}
	}
	if strings.Contains(logs.String(), "secret-token") {
		t.Fatalf("logs leak the Authorization header: %s", logs.String())
	}
}

func TestLoggerWritesStructuredRecordWithoutHeaders(t *testing.T) {
	r, _, logs := newTracedRouter(t)
	r.GET("/items/:id", func(c *gin.Context) { c.Status(http.StatusNotFound) })

	req := httptest.NewRequest(http.MethodGet, "/items/42", nil)
	req.Header.Set("Cookie", "session=secret-cookie")
	r.ServeHTTP(httptest.NewRecorder(), req)

	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &rec); err != nil {
		t.Fatalf("expected one JSON log record, got %q: %v", logs.String(), err)
	}
	if rec["level"] != "WARN" || rec["route"] != "/items/:id" || rec["http_code"] != float64(404) {
		t.Fatalf("unexpected record: %v", rec)
	}
	if strings.Contains(logs.String(), "secret-cookie") {
		t.Fatalf("logs leak the Cookie header: %s", logs.String())
	}
}
