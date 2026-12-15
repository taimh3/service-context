// Package gormc provides a GORM component (mysql, postgres, sqlite, mssql).
package gormc

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/opentelemetry/tracing"

	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/gormc/dialets"
)

type GormDBType int

const (
	GormDBTypeMySQL GormDBType = iota + 1
	GormDBTypePostgres
	GormDBTypeSQLite
	GormDBTypeMSSQL
	GormDBTypeNotSupported
)

type config struct {
	dsn             string
	driver          string
	maxOpenConns    int
	maxIdleConns    int
	connMaxIdleTime time.Duration
	connMaxLifetime time.Duration
	logLevel        string
	pingTimeout     time.Duration

	skipDefaultTransaction bool
	prepareStmt            bool

	// OpenTelemetry tracing plugin
	otel          bool
	otelMetrics   bool
	otelQueryVars bool
}

// Component is a GORM database component. Flags are prefixed with its ID,
// e.g. for ID "db": -db-dsn, -db-driver, -db-max-open-conns ...
type Component struct {
	id string
	config
	db    *gorm.DB
	sqlDB *sql.DB
}

type Option func(*Component)

func WithDSN(dsn string) Option        { return func(c *Component) { c.dsn = dsn } }
func WithDriver(driver string) Option  { return func(c *Component) { c.driver = driver } }
func WithMaxOpenConns(n int) Option    { return func(c *Component) { c.maxOpenConns = n } }
func WithMaxIdleConns(n int) Option    { return func(c *Component) { c.maxIdleConns = n } }
func WithLogLevel(level string) Option { return func(c *Component) { c.logLevel = level } }
func WithOpenTelemetry(enable bool) Option {
	return func(c *Component) { c.otel = enable }
}

// New creates the component. Options set the defaults of the flags, so flags
// and environment variables still override them.
func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			driver:          "mysql",
			maxOpenConns:    30,
			maxIdleConns:    10,
			connMaxIdleTime: time.Hour,
			logLevel:        "info",
			pingTimeout:     5 * time.Second,
			otelMetrics:     true,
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
	sctx.SecretVar(fs, &c.dsn, p+"dsn", c.dsn, "Database DSN")
	fs.StringVar(&c.driver, p+"driver", c.driver, "Database driver: mysql | postgres | sqlite | mssql")
	fs.IntVar(&c.maxOpenConns, p+"max-open-conns", c.maxOpenConns, "Maximum number of open connections")
	fs.IntVar(&c.maxIdleConns, p+"max-idle-conns", c.maxIdleConns, "Maximum number of idle connections")
	fs.DurationVar(&c.connMaxIdleTime, p+"conn-max-idle-time", c.connMaxIdleTime, "Maximum time a connection may be idle (0 = no limit)")
	fs.DurationVar(&c.connMaxLifetime, p+"conn-max-lifetime", c.connMaxLifetime, "Maximum time a connection may be reused (0 = no limit)")
	fs.DurationVar(&c.pingTimeout, p+"ping-timeout", c.pingTimeout, "Timeout of the connectivity check in Activate")
	fs.StringVar(&c.logLevel, p+"log-level", c.logLevel, "Log level: info | debug | trace (debug and trace log every SQL query)")
	fs.BoolVar(&c.skipDefaultTransaction, p+"skip-default-transaction", c.skipDefaultTransaction, "Skip the transaction GORM wraps around single create/update/delete")
	fs.BoolVar(&c.prepareStmt, p+"prepare-stmt", c.prepareStmt, "Cache prepared statements")
	fs.BoolVar(&c.otel, p+"otel", c.otel, "Enable the OpenTelemetry tracing plugin")
	fs.BoolVar(&c.otelMetrics, p+"otel-metrics", c.otelMetrics, "Enable OpenTelemetry connection-pool metrics (with -"+p+"otel)")
	fs.BoolVar(&c.otelQueryVars, p+"otel-query-vars", c.otelQueryVars, "Include SQL query variables (may contain user data) in span attributes")
}

func (c *Component) Activate(ctx context.Context, _ sctx.ServiceContext) error {
	dbType := getDBType(c.driver)
	if dbType == GormDBTypeNotSupported {
		return fmt.Errorf("gormc %s: unsupported driver %q", c.id, c.driver)
	}

	if err := validateLogLevel(c.logLevel); err != nil {
		return fmt.Errorf("gormc %s: %w", c.id, err)
	}

	log := slog.With(slog.String("component", c.id))
	log.Info("Connecting to database", slog.String("driver", c.driver))

	db, err := c.open(dbType)
	if err != nil {
		return fmt.Errorf("gormc %s: open: %w", c.id, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("gormc %s: %w", c.id, err)
	}
	// Pool settings live on the shared *sql.DB, so they are applied once here
	// and hold for every session returned by GetDB, whatever the log level.
	sqlDB.SetMaxOpenConns(c.maxOpenConns)
	sqlDB.SetMaxIdleConns(c.maxIdleConns)
	sqlDB.SetConnMaxIdleTime(c.connMaxIdleTime)
	sqlDB.SetConnMaxLifetime(c.connMaxLifetime)

	pingCtx, cancel := context.WithTimeout(ctx, c.pingTimeout)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return fmt.Errorf("gormc %s: ping: %w", c.id, err)
	}

	// Register the tracing plugin once on the root DB; sessions share its callbacks.
	if c.otel {
		if err := db.Use(tracing.NewPlugin(c.tracingOptions()...)); err != nil {
			_ = sqlDB.Close()
			return fmt.Errorf("gormc %s: tracing plugin: %w", c.id, err)
		}
	}

	if c.isDebug() {
		db = db.Debug()
	}
	c.db, c.sqlDB = db, sqlDB
	log.Info("Connected to database")
	return nil
}

func (c *Component) Stop(_ context.Context) error {
	if c.sqlDB == nil {
		return nil
	}
	err := c.sqlDB.Close()
	c.db, c.sqlDB = nil, nil
	return err
}

// GetDB returns a new session of the root DB (safe for concurrent use), or
// nil before Activate / after Stop.
func (c *Component) GetDB() *gorm.DB {
	if c.db == nil {
		return nil
	}
	return c.db.Session(&gorm.Session{NewDB: true})
}

func validateLogLevel(level string) error {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", "info", "debug", "trace", "warn", "warning", "error", "silent":
		return nil
	default:
		return fmt.Errorf("invalid log level %q (want info | debug | trace | warn | error | silent)", level)
	}
}

func (c *Component) isDebug() bool {
	l := strings.ToLower(c.logLevel)
	return l == "debug" || l == "trace"
}

func (c *Component) tracingOptions() []tracing.Option {
	var opts []tracing.Option
	if !c.otelMetrics {
		opts = append(opts, tracing.WithoutMetrics())
	}
	if !c.otelQueryVars {
		opts = append(opts, tracing.WithoutQueryVariables())
	}
	return opts
}

func getDBType(dbType string) GormDBType {
	switch strings.ToLower(dbType) {
	case "mysql":
		return GormDBTypeMySQL
	case "postgres":
		return GormDBTypePostgres
	case "sqlite":
		return GormDBTypeSQLite
	case "mssql":
		return GormDBTypeMSSQL
	}
	return GormDBTypeNotSupported
}

func (c *Component) open(t GormDBType) (*gorm.DB, error) {
	cfg := &gorm.Config{
		SkipDefaultTransaction: c.skipDefaultTransaction,
		PrepareStmt:            c.prepareStmt,
	}
	if !c.isDebug() {
		cfg.Logger = logger.Default.LogMode(logger.Silent)
	}

	switch t {
	case GormDBTypeMySQL:
		return dialets.MySqlDB(c.dsn, cfg)
	case GormDBTypePostgres:
		return dialets.PostgresDB(c.dsn, cfg)
	case GormDBTypeSQLite:
		return dialets.SQLiteDB(c.dsn, cfg)
	case GormDBTypeMSSQL:
		return dialets.MSSqlDB(c.dsn, cfg)
	}
	return nil, errors.New("unsupported driver")
}
