// Package redisc provides a Redis (standalone or cluster) client component.
package redisc

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"

	sctx "github.com/taimaifika/service-context/v2"
)

type config struct {
	addrs    string
	username string
	password string
	db       int
	protocol int // 0 (auto), 2 (RESP2 for Redis 6/proxies), 3 (RESP3)

	cluster                   bool
	disableIdentity           bool
	disableMaintNotifications bool
	pingTimeout               time.Duration

	otelTraces  bool
	otelMetrics bool
}

// Component owns a redis.UniversalClient (a *redis.Client or a
// *redis.ClusterClient depending on -<id>-cluster).
type Component struct {
	id string
	config
	client redis.UniversalClient
}

type Option func(*Component)

func WithAddrs(addrs ...string) Option {
	return func(c *Component) { c.addrs = strings.Join(addrs, ",") }
}
func WithUsername(username string) Option { return func(c *Component) { c.username = username } }
func WithPassword(password string) Option { return func(c *Component) { c.password = password } }
func WithDB(db int) Option                { return func(c *Component) { c.db = db } }
func WithProtocol(protocol int) Option    { return func(c *Component) { c.protocol = protocol } }
func WithCluster(cluster bool) Option     { return func(c *Component) { c.cluster = cluster } }
func WithDisableIdentity(disable bool) Option {
	return func(c *Component) { c.disableIdentity = disable }
}
func WithDisableMaintNotifications(disable bool) Option {
	return func(c *Component) { c.disableMaintNotifications = disable }
}

// WithOpenTelemetry enables tracing and/or metrics instrumentation.
func WithOpenTelemetry(traces, metrics bool) Option {
	return func(c *Component) { c.otelTraces, c.otelMetrics = traces, metrics }
}

func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			addrs:                     "localhost:6379",
			disableIdentity:           true,
			disableMaintNotifications: true,
			pingTimeout:               5 * time.Second,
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
	fs.StringVar(&c.addrs, p+"addrs", c.addrs, "Comma-separated addresses (standalone uses the first one)")
	fs.StringVar(&c.username, p+"username", c.username, "ACL username (Redis 6+)")
	sctx.SecretVar(fs, &c.password, p+"password", c.password, "Password")
	fs.IntVar(&c.db, p+"db", c.db, "Database index (standalone only)")
	fs.IntVar(&c.protocol, p+"protocol", c.protocol, "Protocol: 0 auto | 2 RESP2 | 3 RESP3")
	fs.BoolVar(&c.cluster, p+"cluster", c.cluster, "Use Redis Cluster")
	fs.BoolVar(&c.disableIdentity, p+"disable-identity", c.disableIdentity, "Do not send CLIENT SETINFO on connect (Redis < 7.2)")
	fs.BoolVar(&c.disableMaintNotifications, p+"disable-maint-notifications", c.disableMaintNotifications, "Do not send CLIENT MAINT_NOTIFICATIONS on connect")
	fs.DurationVar(&c.pingTimeout, p+"ping-timeout", c.pingTimeout, "Timeout of the connectivity check in Activate")
	fs.BoolVar(&c.otelTraces, p+"otel-traces", c.otelTraces, "Enable OpenTelemetry tracing")
	fs.BoolVar(&c.otelMetrics, p+"otel-metrics", c.otelMetrics, "Enable OpenTelemetry metrics")
}

func (c *Component) newClient() (redis.UniversalClient, error) {
	var addrs []string
	for _, a := range strings.Split(c.addrs, ",") {
		if a = strings.TrimSpace(a); a != "" {
			addrs = append(addrs, a)
		}
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("redisc %s: no address configured", c.id)
	}

	var maint *maintnotifications.Config
	if c.disableMaintNotifications {
		maint = &maintnotifications.Config{Mode: maintnotifications.ModeDisabled}
	}

	if c.cluster {
		return redis.NewClusterClient(&redis.ClusterOptions{
			Addrs:                    addrs,
			Username:                 c.username,
			Password:                 c.password,
			Protocol:                 c.protocol,
			DisableIdentity:          c.disableIdentity,
			MaintNotificationsConfig: maint,
		}), nil
	}
	return redis.NewClient(&redis.Options{
		Addr:                     addrs[0],
		Username:                 c.username,
		Password:                 c.password,
		DB:                       c.db,
		Protocol:                 c.protocol,
		DisableIdentity:          c.disableIdentity,
		MaintNotificationsConfig: maint,
	}), nil
}

func (c *Component) Activate(ctx context.Context, _ sctx.ServiceContext) error {
	client, err := c.newClient()
	if err != nil {
		return err
	}

	if c.otelTraces {
		if err := redisotel.InstrumentTracing(client); err != nil {
			_ = client.Close()
			return fmt.Errorf("redisc %s: tracing: %w", c.id, err)
		}
	}
	if c.otelMetrics {
		if err := redisotel.InstrumentMetrics(client); err != nil {
			_ = client.Close()
			return fmt.Errorf("redisc %s: metrics: %w", c.id, err)
		}
	}

	log := slog.With(slog.String("component", c.id))
	log.Info("Connecting to Redis", slog.Bool("cluster", c.cluster))

	pingCtx, cancel := context.WithTimeout(ctx, c.pingTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return fmt.Errorf("redisc %s: ping: %w", c.id, err)
	}

	c.client = client
	log.Info("Connected to Redis")
	return nil
}

func (c *Component) Stop(_ context.Context) error {
	if c.client == nil {
		return nil
	}
	err := c.client.Close()
	c.client = nil
	return err
}

// Client returns the client: a *redis.Client in standalone mode or a
// *redis.ClusterClient in cluster mode (nil before Activate).
func (c *Component) Client() redis.UniversalClient { return c.client }
