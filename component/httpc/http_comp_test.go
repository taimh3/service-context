package httpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type dummyResponse struct {
	Message string `json:"message"`
}

func newComponent(t *testing.T, opts ...Option) *Component {
	t.Helper()
	c := New("http", opts...)
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if err := c.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}
	t.Cleanup(func() { _ = c.Stop(context.Background()) })
	return c
}

func TestLifecycle(t *testing.T) {
	c := newComponent(t)
	if c.ID() != "http" || c.Client() == nil {
		t.Fatal("expected ID 'http' and a client")
	}
}

func TestInvalidProxy(t *testing.T) {
	if err := New("http", WithProxy("::bad")).Activate(context.Background(), nil); err == nil {
		t.Fatal("expected invalid proxy error")
	}
}

func TestDo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Custom-Header") != "TestValue" {
			http.Error(w, "missing custom header", http.StatusBadRequest)
			return
		}
		msg := "hello world"
		if r.Method == http.MethodPost {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			msg = "received: " + body["name"]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dummyResponse{Message: msg})
	}))
	defer server.Close()

	c := newComponent(t)
	header := http.Header{"X-Custom-Header": {"TestValue"}}

	t.Run("GET", func(t *testing.T) {
		resp, err := c.Do(context.Background(), Request{URL: server.URL, Header: header, TraceBody: true}, nil)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("Do = %v, %v", resp, err)
		}
	})

	t.Run("POST JSON with decode", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"name": "tester"})
		var out dummyResponse
		resp, err := c.Do(context.Background(), Request{
			Method: http.MethodPost, URL: server.URL, Header: header,
			Body: bytes.NewReader(body), Timeout: 2 * time.Second, TraceBody: true,
		}, &out)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("Do = %v, %v", resp, err)
		}
		if out.Message != "received: tester" {
			t.Fatalf("unexpected message %q", out.Message)
		}
	})

	t.Run("non-2xx with out skips JSON decode", func(t *testing.T) {
		badGw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
		}))
		defer badGw.Close()

		var out dummyResponse
		resp, err := c.Do(context.Background(), Request{URL: badGw.URL}, &out)
		if err != nil || resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("Do = %v, %v", resp, err)
		}
	})

	t.Run("non-2xx is not an error", func(t *testing.T) {
		resp, err := c.Do(context.Background(), Request{URL: server.URL}, nil)
		if err != nil || resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("Do = %v, %v", resp, err)
		}
	})

	t.Run("invalid URL", func(t *testing.T) {
		if _, err := c.Do(context.Background(), Request{URL: "::invalid-url"}, nil); err == nil {
			t.Fatal("expected error for invalid URL")
		}
	})
}

func TestMaxResponseBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer server.Close()

	c := newComponent(t, WithMaxResponseBytes(10))
	if _, err := c.Do(context.Background(), Request{URL: server.URL}, nil); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected ErrResponseTooLarge, got %v", err)
	}
}

func TestProxyReusesConnections(t *testing.T) {
	var conns, requests atomic.Int32
	// A plain HTTP forward proxy: requests arrive with an absolute URL.
	proxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if !r.URL.IsAbs() {
			http.Error(w, "not proxied", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"message":"via proxy"}`))
	}))
	proxy.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	proxy.Start()
	defer proxy.Close()

	c := newComponent(t, WithProxy(proxy.URL))
	for range 5 {
		var out dummyResponse
		resp, err := c.Do(context.Background(), Request{URL: "http://upstream.invalid/x"}, &out)
		if err != nil || resp.StatusCode != http.StatusOK || out.Message != "via proxy" {
			t.Fatalf("Do = %v, %+v, %v", resp, out, err)
		}
	}
	if requests.Load() != 5 {
		t.Fatalf("expected 5 proxied requests, got %d", requests.Load())
	}
	if conns.Load() != 1 {
		t.Fatalf("expected the proxy connection to be reused, got %d connections", conns.Load())
	}
}

func TestPerRequestTimeoutCanExceedClientDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(60 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	c := newComponent(t, WithTimeout(20*time.Millisecond))
	resp, err := c.Do(context.Background(), Request{URL: server.URL, Timeout: 300 * time.Millisecond}, nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected request with longer per-call timeout to succeed, got %v, %v", resp, err)
	}
}

func TestSpanRecordsErrors(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	c := newComponent(t)
	if _, err := c.Do(context.Background(), Request{URL: server.URL}, nil); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if _, err := c.Do(context.Background(), Request{URL: server.URL}, nil); err == nil {
		t.Fatal("expected connection error")
	}

	spans := exp.GetSpans()
	if len(spans) != 2 {
		t.Fatalf("expected exactly 2 spans (no double-span), got %d", len(spans))
	}
	var errSpans int
	for _, s := range spans {
		if s.Status.Code == codes.Error {
			errSpans++
		}
	}
	if errSpans != 2 {
		t.Fatalf("expected 2 error spans (5xx and transport error), got %d", errSpans)
	}
}
