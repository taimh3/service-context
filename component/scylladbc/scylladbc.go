// Package scylladbc provides a ScyllaDB/Cassandra session component.
package scylladbc

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gocql/gocql"
	"github.com/scylladb/gocqlx/v3"

	sctx "github.com/taimaifika/service-context/v2"
)

type config struct {
	hosts                    string
	username                 string
	password                 string
	keyspace                 string
	consistency              string
	localDC                  string
	timeout                  time.Duration
	connectTimeout           time.Duration
	disableInitialHostLookup bool
	numConns                 int
}

// Component owns one shared, goroutine-safe session created in Activate.
// Flags for ID "scylla": -scylla-hosts, -scylla-keyspace, ...
type Component struct {
	id string
	config
	session gocqlx.Session
}

type Option func(*Component)

func WithHosts(hosts ...string) Option {
	return func(c *Component) { c.hosts = strings.Join(hosts, ",") }
}
func WithKeyspace(ks string) Option { return func(c *Component) { c.keyspace = ks } }
func WithLocalDC(dc string) Option  { return func(c *Component) { c.localDC = dc } }

func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			hosts:                    "localhost:9042",
			consistency:              "LOCAL_QUORUM",
			timeout:                  10 * time.Second,
			connectTimeout:           10 * time.Second,
			disableInitialHostLookup: false,
			numConns:                 10,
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
	fs.StringVar(&c.hosts, p+"hosts", c.hosts, "Comma-separated contact points, e.g. host1:9042,host2:9042")
	fs.StringVar(&c.username, p+"username", c.username, "Username (empty = no authentication)")
	sctx.SecretVar(fs, &c.password, p+"password", c.password, "Password")
	fs.StringVar(&c.keyspace, p+"keyspace", c.keyspace, "Keyspace (required)")
	fs.StringVar(&c.consistency, p+"consistency", c.consistency, "Default consistency, e.g. LOCAL_QUORUM, QUORUM, ONE")
	fs.StringVar(&c.localDC, p+"local-dc", c.localDC, "Local datacenter for DC-aware routing (empty = round robin)")
	fs.DurationVar(&c.timeout, p+"timeout", c.timeout, "Query timeout")
	fs.DurationVar(&c.connectTimeout, p+"connect-timeout", c.connectTimeout, "Connection timeout")
	fs.BoolVar(&c.disableInitialHostLookup, p+"disable-initial-host-lookup", c.disableInitialHostLookup, "Only use the contact points (no peer discovery), e.g. behind NAT")
	fs.IntVar(&c.numConns, p+"num-conns", c.numConns, "Connections per host (per shard is automatic with the scylla driver)")
}

func (c *Component) cluster() (*gocql.ClusterConfig, error) {
	var hosts []string
	for _, h := range strings.Split(c.hosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 || c.keyspace == "" {
		return nil, fmt.Errorf("scylladbc %s: hosts and keyspace are required (hosts=%q keyspace=%q)", c.id, c.hosts, c.keyspace)
	}

	var consistency gocql.Consistency
	if err := consistency.UnmarshalText([]byte(strings.ToUpper(c.consistency))); err != nil {
		return nil, fmt.Errorf("scylladbc %s: %w", c.id, err)
	}

	cluster := gocql.NewCluster(hosts...)
	cluster.Keyspace = c.keyspace
	cluster.Consistency = consistency
	cluster.Timeout = c.timeout
	cluster.ConnectTimeout = c.connectTimeout
	cluster.NumConns = c.numConns
	cluster.DisableInitialHostLookup = c.disableInitialHostLookup

	fallback := gocql.RoundRobinHostPolicy()
	if c.localDC != "" {
		fallback = gocql.DCAwareRoundRobinPolicy(c.localDC)
	}
	cluster.PoolConfig.HostSelectionPolicy = gocql.TokenAwareHostPolicy(fallback)

	if c.username != "" {
		cluster.Authenticator = gocql.PasswordAuthenticator{Username: c.username, Password: c.password}
	}
	return cluster, nil
}

// Activate validates the configuration and opens the shared session, so
// connectivity problems surface at startup.
func (c *Component) Activate(_ context.Context, _ sctx.ServiceContext) error {
	cluster, err := c.cluster()
	if err != nil {
		return err
	}

	log := slog.With(slog.String("component", c.id))
	log.Info("Connecting to ScyllaDB", slog.String("keyspace", c.keyspace))

	session, err := gocqlx.WrapSession(cluster.CreateSession())
	if err != nil {
		return fmt.Errorf("scylladbc %s: create session: %w", c.id, err)
	}
	c.session = session
	log.Info("Connected to ScyllaDB")
	return nil
}

func (c *Component) Stop(_ context.Context) error {
	if c.session.Session != nil {
		c.session.Close()
		c.session = gocqlx.Session{}
	}
	return nil
}

// Session returns the shared gocql session (nil before Activate).
// Do not close it: Stop does.
func (c *Component) Session() *gocql.Session { return c.session.Session }

// SessionX returns the shared session wrapped by gocqlx.
// Do not close it: Stop does.
func (c *Component) SessionX() gocqlx.Session { return c.session }
