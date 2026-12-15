package mongodbc

import (
	"context"
	"flag"
	"testing"
	"time"
)

func TestDefaultsAndLifecycle(t *testing.T) {
	c := New("mongo")
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))

	if c.uri != "mongodb://localhost:27017" || c.timeout != 10*time.Second {
		t.Fatalf("unexpected defaults: uri=%q timeout=%v", c.uri, c.timeout)
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("Stop before Activate: %v", err)
	}
	if c.Database() != nil || c.Collection("users") != nil {
		t.Fatal("expected Database/Collection to return nil before Activate")
	}
}

func TestOptionsSurviveInitFlags(t *testing.T) {
	c := New("mongo", WithURI("mongodb://db:27017"), WithDatabase("app"))
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if c.uri != "mongodb://db:27017" || c.database != "app" {
		t.Fatal("options overwritten by flag defaults")
	}
}

func TestDatabaseName(t *testing.T) {
	c := New("mongo")
	c.authSource = "admin"
	if c.DatabaseName() != "admin" {
		t.Fatalf("expected fallback to auth source, got %q", c.DatabaseName())
	}
	c.database = "app"
	if c.DatabaseName() != "app" {
		t.Fatalf("expected -database to win, got %q", c.DatabaseName())
	}
}

func TestActivateFailsFast(t *testing.T) {
	c := New("mongo", WithURI("mongodb://127.0.0.1:1"))
	c.serverSelectionTimeout = 200 * time.Millisecond
	start := time.Now()
	if err := c.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected ping error")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("Activate did not honour the server selection timeout")
	}
	if c.Client() != nil {
		t.Fatal("client must stay nil when Activate fails")
	}
}
