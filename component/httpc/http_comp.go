// Package httpc provides an instrumented, pooled HTTP client component.
package httpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	sctx "github.com/taimaifika/service-context/v2"
)

const (
	tracerName = "github.com/taimaifika/service-context/v2/component/httpc"
	// maxTracedBody caps request/response bodies recorded on spans.
	maxTracedBody = 4 << 10
)

// ErrResponseTooLarge is returned when a response body exceeds -<id>-max-response-bytes.
var ErrResponseTooLarge = errors.New("httpc: response body too large")

type config struct {
	timeout             time.Duration
	maxIdleConns        int
	maxIdleConnsPerHost int
	idleConnTimeout     time.Duration
	proxy               string
	maxResponseBytes    int64
}

// Component is an HTTP client with connection pooling and OpenTelemetry
// instrumentation. Use one component per upstream/proxy configuration.
type Component struct {
	id string
	config
	client *http.Client
}

type Option func(*Component)

func WithTimeout(d time.Duration) Option { return func(c *Component) { c.timeout = d } }

// WithProxy routes every request through proxyURL (e.g. http://user:pass@host:3128).
func WithProxy(proxyURL string) Option { return func(c *Component) { c.proxy = proxyURL } }

func WithMaxIdleConnsPerHost(n int) Option {
	return func(c *Component) { c.maxIdleConnsPerHost = n }
}

func WithMaxResponseBytes(n int64) Option {
	return func(c *Component) { c.maxResponseBytes = n }
}

func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			timeout:             5 * time.Second,
			maxIdleConns:        100,
			maxIdleConnsPerHost: 10,
			idleConnTimeout:     90 * time.Second,
			maxResponseBytes:    10 << 20,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *Component) ID() string { return c.id }

func (c *Component) InitFlags(fs *flag.FlagSet) {
	p := c.id + "-"
	fs.DurationVar(&c.timeout, p+"timeout", c.timeout, "Default request timeout (0 = none)")
	fs.IntVar(&c.maxIdleConns, p+"max-idle-conns", c.maxIdleConns, "Maximum idle connections across all hosts")
	fs.IntVar(&c.maxIdleConnsPerHost, p+"max-idle-conns-per-host", c.maxIdleConnsPerHost, "Maximum idle connections per host")
	fs.DurationVar(&c.idleConnTimeout, p+"idle-conn-timeout", c.idleConnTimeout, "How long an idle connection is kept")
	fs.StringVar(&c.proxy, p+"proxy", c.proxy, "Proxy URL; empty uses HTTP_PROXY/HTTPS_PROXY/NO_PROXY")
	fs.Int64Var(&c.maxResponseBytes, p+"max-response-bytes", c.maxResponseBytes, "Maximum response body size read by Do (0 = unlimited)")
}

func (c *Component) Activate(_ context.Context, _ sctx.ServiceContext) error {
	proxy := http.ProxyFromEnvironment
	if c.proxy != "" {
		u, err := url.Parse(c.proxy)
		if err != nil || u.Host == "" {
			return fmt.Errorf("httpc %s: invalid proxy URL %q", c.id, c.proxy)
		}
		proxy = http.ProxyURL(u)
	}

	base := http.DefaultTransport.(*http.Transport).Clone()
	base.Proxy = proxy
	base.MaxIdleConns = c.maxIdleConns
	base.MaxIdleConnsPerHost = c.maxIdleConnsPerHost
	base.IdleConnTimeout = c.idleConnTimeout

	c.client = &http.Client{
		Timeout:   c.timeout,
		Transport: otelhttp.NewTransport(base),
	}
	return nil
}

func (c *Component) Stop(_ context.Context) error {
	if c.client != nil {
		c.client.CloseIdleConnections()
	}
	return nil
}

// Client returns the underlying instrumented *http.Client.
func (c *Component) Client() *http.Client { return c.client }

// Request describes a call made with Do.
type Request struct {
	Method string
	URL    string
	Body   io.Reader
	Header http.Header
	// Timeout overrides the client timeout for this call when > 0.
	Timeout time.Duration
	// TraceBody records request and response bodies (truncated) on the span.
	// Do not enable for payloads that may carry credentials or personal data.
	TraceBody bool
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Do sends req and reads the whole response body. When out is non-nil and the
// body is not empty, the body is JSON-decoded into out. Non-2xx statuses are
// not errors: check Response.StatusCode.
func (c *Component) Do(ctx context.Context, req Request, out any) (resp *Response, err error) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "httpc.Do",
		trace.WithAttributes(attribute.String("http.request.method", req.Method)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()

	if req.Method == "" {
		req.Method = http.MethodGet
	}

	body := req.Body
	if req.TraceBody && body != nil {
		b, err := io.ReadAll(body)
		if err != nil {
			return nil, fmt.Errorf("httpc: read request body: %w", err)
		}
		span.SetAttributes(
			attribute.String("http.request.body", truncate(b)),
			attribute.Int("http.request.body.size", len(b)),
		)
		body = bytes.NewReader(b)
	}

	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return nil, fmt.Errorf("httpc: build request: %w", err)
	}
	for key, values := range req.Header {
		for _, v := range values {
			httpReq.Header.Add(key, v)
		}
	}

	httpResp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("httpc: %s %s: %w", req.Method, httpReq.URL.Redacted(), err)
	}
	defer func() { _ = httpResp.Body.Close() }()

	span.SetAttributes(attribute.Int("http.response.status_code", httpResp.StatusCode))
	if httpResp.StatusCode >= 500 {
		span.SetStatus(codes.Error, httpResp.Status)
	}

	buf, err := c.readBody(httpResp.Body)
	if err != nil {
		return nil, err
	}
	if req.TraceBody {
		span.SetAttributes(
			attribute.String("http.response.body", truncate(buf)),
			attribute.Int("http.response.body.size", len(buf)),
		)
	}

	resp = &Response{StatusCode: httpResp.StatusCode, Header: httpResp.Header, Body: buf}
	if out != nil && len(buf) > 0 {
		if err := json.Unmarshal(buf, out); err != nil {
			return resp, fmt.Errorf("httpc: decode response (status %d): %w", httpResp.StatusCode, err)
		}
	}
	return resp, nil
}

func (c *Component) readBody(r io.Reader) ([]byte, error) {
	if c.maxResponseBytes <= 0 {
		return io.ReadAll(r)
	}
	buf, err := io.ReadAll(io.LimitReader(r, c.maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("httpc: read response body: %w", err)
	}
	if int64(len(buf)) > c.maxResponseBytes {
		return nil, ErrResponseTooLarge
	}
	return buf, nil
}

func truncate(b []byte) string {
	if len(b) > maxTracedBody {
		return string(b[:maxTracedBody]) + "...(truncated)"
	}
	return string(b)
}
