package ginc

import (
	"context"
	"flag"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func newActivated(t *testing.T, opts ...Option) *Component {
	t.Helper()
	c := New("gin", opts...)
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if err := c.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}
	return c
}

func TestDefaults(t *testing.T) {
	c := newActivated(t, WithMode(gin.TestMode))
	if c.Router() == nil || c.Server() == nil {
		t.Fatal("expected router and server after Activate")
	}
	if c.Port() != 3000 {
		t.Fatalf("expected default port 3000, got %d", c.Port())
	}
	// Stop without Start is a no-op.
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestInvalidMode(t *testing.T) {
	if err := New("gin", WithMode("prod")).Activate(context.Background(), nil); err == nil {
		t.Fatal("expected invalid mode error")
	}
}

func TestStartServeAndGracefulStop(t *testing.T) {
	c := newActivated(t, WithMode(gin.TestMode), WithHost("127.0.0.1"), WithPort(0))

	release := make(chan struct{})
	c.Router().GET("/slow", func(ctx *gin.Context) {
		<-release
		ctx.String(http.StatusOK, "done")
	})

	if err := c.Start(); err != nil {
		t.Fatalf("Start error: %v", err)
	}
	if err := c.Start(); err == nil {
		t.Fatal("expected error on second Start")
	}

	url := "http://" + c.Addr().String() + "/slow"
	type result struct {
		body string
		err  error
	}
	resCh := make(chan result, 1)
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			resCh <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		resCh <- result{string(b), err}
	}()

	// Wait until the request is in flight, then shut down while it runs.
	time.Sleep(100 * time.Millisecond)
	stopDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stopDone <- c.Stop(ctx)
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)

	if r := <-resCh; r.err != nil || r.body != "done" {
		t.Fatalf("in-flight request not completed: %+v", r)
	}
	if err := <-stopDone; err != nil {
		t.Fatalf("Stop error: %v", err)
	}
	if err := <-c.Err(); err != nil {
		t.Fatalf("serve error: %v", err)
	}
}
