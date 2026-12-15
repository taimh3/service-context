// Package ginc provides a gin engine and the HTTP server that serves it.
package ginc

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	sctx "github.com/taimaifika/service-context/v2"
)

type config struct {
	host              string
	port              int
	mode              string
	readHeaderTimeout time.Duration
	readTimeout       time.Duration
	writeTimeout      time.Duration
	idleTimeout       time.Duration
}

// Component owns a *gin.Engine and its *http.Server.
//
// Typical use: Load the service context, register routes on Router(), call
// Start(), wait for a signal, then ServiceContext.Stop (which shuts the
// server down gracefully within the ctx deadline).
// Flags for ID "gin": -gin-port, -gin-mode, -gin-read-timeout, ...
type Component struct {
	id string
	config

	router *gin.Engine
	srv    *http.Server

	mu       sync.Mutex
	listener net.Listener
	serveErr chan error
}

type Option func(*Component)

func WithPort(port int) Option    { return func(c *Component) { c.port = port } }
func WithHost(host string) Option { return func(c *Component) { c.host = host } }

// WithMode sets the gin mode: debug | release | test.
func WithMode(mode string) Option { return func(c *Component) { c.mode = mode } }

func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			port:              3000,
			mode:              gin.DebugMode,
			readHeaderTimeout: 10 * time.Second,
			idleTimeout:       120 * time.Second,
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
	fs.StringVar(&c.host, p+"host", c.host, "Listen host (empty = all interfaces)")
	fs.IntVar(&c.port, p+"port", c.port, "Listen port (0 = random)")
	fs.StringVar(&c.mode, p+"mode", c.mode, "Gin mode: debug | release | test")
	fs.DurationVar(&c.readHeaderTimeout, p+"read-header-timeout", c.readHeaderTimeout, "Max time to read request headers")
	fs.DurationVar(&c.readTimeout, p+"read-timeout", c.readTimeout, "Max time to read the whole request (0 = none)")
	fs.DurationVar(&c.writeTimeout, p+"write-timeout", c.writeTimeout, "Max time to write the response (0 = none)")
	fs.DurationVar(&c.idleTimeout, p+"idle-timeout", c.idleTimeout, "Keep-alive idle timeout")
}

func (c *Component) Activate(_ context.Context, _ sctx.ServiceContext) error {
	switch c.mode {
	case gin.DebugMode, gin.ReleaseMode, gin.TestMode:
		gin.SetMode(c.mode)
	default:
		return fmt.Errorf("ginc %s: invalid mode %q (want debug | release | test)", c.id, c.mode)
	}

	c.router = gin.New()
	c.srv = &http.Server{
		Addr:              net.JoinHostPort(c.host, fmt.Sprint(c.port)),
		Handler:           c.router,
		ReadHeaderTimeout: c.readHeaderTimeout,
		ReadTimeout:       c.readTimeout,
		WriteTimeout:      c.writeTimeout,
		IdleTimeout:       c.idleTimeout,
	}
	return nil
}

// Start listens on the configured address and serves in a background
// goroutine. Listen errors are returned; later serve errors are reported by
// Err.
func (c *Component) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.srv == nil {
		return fmt.Errorf("ginc %s: Start called before Activate", c.id)
	}
	if c.listener != nil {
		return fmt.Errorf("ginc %s: already started", c.id)
	}

	ln, err := net.Listen("tcp", c.srv.Addr)
	if err != nil {
		return fmt.Errorf("ginc %s: listen: %w", c.id, err)
	}
	c.listener = ln
	c.serveErr = make(chan error, 1)

	slog.Info("HTTP server started", slog.String("component", c.id), slog.String("addr", ln.Addr().String()))
	go func(errCh chan<- error) {
		err := c.srv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
		close(errCh)
	}(c.serveErr)
	return nil
}

// Err returns a channel that receives the serve error (nil on graceful
// shutdown) once the server stops. It is nil before Start.
func (c *Component) Err() <-chan error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serveErr
}

// Addr returns the listening address once started (useful with port 0).
func (c *Component) Addr() net.Addr {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.listener == nil {
		return nil
	}
	return c.listener.Addr()
}

// Stop gracefully shuts the server down, waiting for in-flight requests
// until ctx is done.
func (c *Component) Stop(ctx context.Context) error {
	c.mu.Lock()
	started := c.listener != nil
	c.mu.Unlock()
	if !started {
		return nil
	}

	slog.Info("Shutting down HTTP server", slog.String("component", c.id))
	if err := c.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("ginc %s: shutdown: %w", c.id, err)
	}
	return nil
}

// Router returns the gin engine (nil before Activate).
func (c *Component) Router() *gin.Engine { return c.router }

// Port returns the configured port.
func (c *Component) Port() int { return c.port }

// Server returns the underlying *http.Server (nil before Activate), e.g. to
// serve it yourself instead of calling Start.
func (c *Component) Server() *http.Server { return c.srv }
