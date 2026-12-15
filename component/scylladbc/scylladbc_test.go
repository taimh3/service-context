package scylladbc

import (
	"context"
	"flag"
	"testing"
	"time"

	"github.com/gocql/gocql"
)

func TestDefaultsAndLifecycle(t *testing.T) {
	c := New("scylla")
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if c.timeout != 10*time.Second || c.consistency != "LOCAL_QUORUM" {
		t.Fatalf("unexpected defaults: %+v", c.config)
	}
	if c.Session() != nil {
		t.Fatal("expected nil session before Activate")
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestActivateValidation(t *testing.T) {
	cases := map[string]*Component{
		"empty keyspace":      New("scylla", WithHosts("localhost:9042")),
		"empty hosts":         New("scylla", WithHosts(" , "), WithKeyspace("ks")),
		"invalid consistency": New("scylla", WithKeyspace("ks")),
	}
	cases["invalid consistency"].consistency = "NOPE"

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if err := c.Activate(context.Background(), nil); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestClusterConfig(t *testing.T) {
	c := New("scylla", WithHosts("a:9042", "b:9042"), WithKeyspace("ks"), WithLocalDC("dc1"))
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	c.username, c.password = "u", "p"

	cluster, err := c.cluster()
	if err != nil {
		t.Fatal(err)
	}
	if len(cluster.Hosts) != 2 || cluster.Keyspace != "ks" || cluster.Consistency != gocql.LocalQuorum {
		t.Fatalf("unexpected cluster config: hosts=%v ks=%s cons=%v", cluster.Hosts, cluster.Keyspace, cluster.Consistency)
	}
	if cluster.Authenticator == nil || cluster.PoolConfig.HostSelectionPolicy == nil {
		t.Fatal("expected authenticator and host selection policy")
	}
}

func TestActivateFailsWithoutCluster(t *testing.T) {
	c := New("scylla", WithHosts("127.0.0.1:1"), WithKeyspace("ks"))
	c.connectTimeout = 200 * time.Millisecond
	c.disableInitialHostLookup = true
	if err := c.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected connection error")
	}
}
