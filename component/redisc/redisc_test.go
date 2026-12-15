package redisc

import (
	"context"
	"flag"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestOptionsSurviveInitFlags(t *testing.T) {
	c := New("redis",
		WithAddrs("redis:6379"),
		WithUsername("myuser"),
		WithPassword("mypass"),
		WithDB(2),
		WithProtocol(2),
		WithCluster(true),
		WithDisableIdentity(false),
		WithOpenTelemetry(true, true),
	)
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))

	if c.ID() != "redis" || c.addrs != "redis:6379" || c.username != "myuser" || c.password != "mypass" ||
		c.db != 2 || c.protocol != 2 || !c.cluster || c.disableIdentity || !c.otelTraces || !c.otelMetrics {
		t.Fatalf("options overwritten by flag defaults: %+v", c.config)
	}
}

func TestDefaults(t *testing.T) {
	c := New("redis")
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if c.addrs != "localhost:6379" || c.cluster {
		t.Fatalf("expected standalone localhost:6379 by default, got %+v", c.config)
	}
}

func TestNewClientMode(t *testing.T) {
	c := New("redis", WithAddrs("a:6379", "b:6379"))
	client, err := c.newClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := client.(*redis.Client); !ok {
		t.Fatalf("expected *redis.Client, got %T", client)
	}
	_ = client.Close()

	c = New("redis", WithAddrs("a:6379", "b:6379"), WithCluster(true))
	client, err = c.newClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := client.(*redis.ClusterClient); !ok {
		t.Fatalf("expected *redis.ClusterClient, got %T", client)
	}
	_ = client.Close()

	if _, err := New("redis", WithAddrs(" ")).newClient(); err == nil {
		t.Fatal("expected error without address")
	}
}

func TestActivateFailsFast(t *testing.T) {
	c := New("redis", WithAddrs("127.0.0.1:1"))
	c.pingTimeout = 300 * time.Millisecond
	if err := c.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected ping error")
	}
	if c.Client() != nil {
		t.Fatal("client must stay nil when Activate fails")
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}
