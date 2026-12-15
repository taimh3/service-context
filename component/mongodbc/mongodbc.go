// Package mongodbc provides a MongoDB client component.
package mongodbc

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.opentelemetry.io/contrib/instrumentation/go.mongodb.org/mongo-driver/v2/mongo/otelmongo"

	sctx "github.com/taimaifika/service-context/v2"
)

type config struct {
	uri                    string
	username               string
	password               string
	authMechanism          string
	authSource             string
	database               string
	maxPoolSize            uint64
	minPoolSize            uint64
	timeout                time.Duration
	connectTimeout         time.Duration
	serverSelectionTimeout time.Duration

	otel                bool
	otelCaptureCommands bool
}

// Component owns a *mongo.Client. Flags for ID "mongodb": -mongodb-uri,
// -mongodb-database, -mongodb-username, ...
type Component struct {
	id string
	config
	client *mongo.Client
}

type Option func(*Component)

func WithURI(uri string) Option            { return func(c *Component) { c.uri = uri } }
func WithDatabase(name string) Option      { return func(c *Component) { c.database = name } }
func WithOpenTelemetry(enable bool) Option { return func(c *Component) { c.otel = enable } }

func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			uri:                    "mongodb://localhost:27017",
			minPoolSize:            0,
			maxPoolSize:            100,
			timeout:                10 * time.Second,
			connectTimeout:         30 * time.Second,
			serverSelectionTimeout: 30 * time.Second,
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
	sctx.SecretVar(fs, &c.uri, p+"uri", c.uri, "MongoDB connection string")
	fs.StringVar(&c.database, p+"database", c.database, "Default database used by Database()/Collection(); falls back to -"+p+"auth-source")
	fs.StringVar(&c.username, p+"username", c.username, "Username (empty = credentials from the URI or none)")
	sctx.SecretVar(fs, &c.password, p+"password", c.password, "Password")
	fs.StringVar(&c.authMechanism, p+"auth-mechanism", c.authMechanism, "Auth mechanism, e.g. SCRAM-SHA-256, MONGODB-X509, MONGODB-AWS (empty = negotiate)")
	fs.StringVar(&c.authSource, p+"auth-source", c.authSource, "Database holding the user credentials")
	fs.Uint64Var(&c.minPoolSize, p+"min-pool-size", c.minPoolSize, "Minimum connection pool size")
	fs.Uint64Var(&c.maxPoolSize, p+"max-pool-size", c.maxPoolSize, "Maximum connection pool size")
	fs.DurationVar(&c.timeout, p+"timeout", c.timeout, "Default operation timeout (client-side CSOT)")
	fs.DurationVar(&c.connectTimeout, p+"connect-timeout", c.connectTimeout, "Timeout to establish a connection")
	fs.DurationVar(&c.serverSelectionTimeout, p+"server-selection-timeout", c.serverSelectionTimeout, "Timeout to select a server; also bounds the ping in Activate")
	fs.BoolVar(&c.otel, p+"otel", c.otel, "Enable OpenTelemetry instrumentation")
	fs.BoolVar(&c.otelCaptureCommands, p+"otel-capture-commands", c.otelCaptureCommands, "Record full commands (may contain user data) on spans")
}

func (c *Component) Activate(ctx context.Context, _ sctx.ServiceContext) error {
	opts := options.Client().
		ApplyURI(c.uri).
		SetMinPoolSize(c.minPoolSize).
		SetMaxPoolSize(c.maxPoolSize).
		SetTimeout(c.timeout).
		SetConnectTimeout(c.connectTimeout).
		SetServerSelectionTimeout(c.serverSelectionTimeout)

	if c.username != "" {
		opts.SetAuth(options.Credential{
			Username:      c.username,
			Password:      c.password,
			AuthMechanism: c.authMechanism,
			AuthSource:    c.authSource,
		})
	}
	if c.otel {
		opts.Monitor = otelmongo.NewMonitor(otelmongo.WithCommandAttributeDisabled(!c.otelCaptureCommands))
	}

	log := slog.With(slog.String("component", c.id))
	log.Info("Connecting to MongoDB")

	client, err := mongo.Connect(opts)
	if err != nil {
		return fmt.Errorf("mongodbc %s: connect: %w", c.id, err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, c.serverSelectionTimeout)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		disconnCtx, disconnCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer disconnCancel()
		_ = client.Disconnect(disconnCtx)
		return fmt.Errorf("mongodbc %s: ping: %w", c.id, err)
	}

	c.client = client
	log.Info("Connected to MongoDB")
	return nil
}

func (c *Component) Stop(ctx context.Context) error {
	if c.client == nil {
		return nil
	}
	err := c.client.Disconnect(ctx)
	c.client = nil
	if err != nil {
		return fmt.Errorf("mongodbc %s: disconnect: %w", c.id, err)
	}
	return nil
}

// Client returns the underlying client (nil before Activate).
func (c *Component) Client() *mongo.Client { return c.client }

// DatabaseName returns -<id>-database, or -<id>-auth-source when unset.
func (c *Component) DatabaseName() string {
	if c.database != "" {
		return c.database
	}
	return c.authSource
}

// Database returns the default database (see DatabaseName), or nil before
// Activate / after Stop.
func (c *Component) Database() *mongo.Database {
	if c.client == nil {
		return nil
	}
	return c.client.Database(c.DatabaseName())
}

// Collection returns a collection of the default database, or nil before
// Activate / after Stop.
func (c *Component) Collection(name string) *mongo.Collection {
	db := c.Database()
	if db == nil {
		return nil
	}
	return db.Collection(name)
}
