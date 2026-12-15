package ginc

import (
	"context"
	"flag"
	"testing"

	sctx "github.com/taimaifika/service-context/v2"
)

func TestGinComponentLifecycle(t *testing.T) {
	g := NewGin("gin")
	if g.ID() != "gin" {
		t.Fatalf("expected ID 'gin', got '%s'", g.ID())
	}

	g.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))

	sv := sctx.NewServiceContext(sctx.WithName("test-service"))

	if err := g.Activate(context.Background(), sv); err != nil {
		t.Fatalf("Activate error: %v", err)
	}

	if g.GetRouter() == nil {
		t.Fatal("expected non-nil gin router")
	}

	if g.GetPort() != 3000 {
		t.Fatalf("expected default port 3000, got %d", g.GetPort())
	}

	if err := g.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestGinComponentReleaseMode(t *testing.T) {
	g := NewGin("gin")
	g.Config.ginMode = "release"
	sv := sctx.NewServiceContext(sctx.WithName("test-service"))

	if err := g.Activate(context.Background(), sv); err != nil {
		t.Fatalf("Activate error: %v", err)
	}
}
