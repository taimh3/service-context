package sctx

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/taimaifika/service-context/v2/flagenv"
)

const (
	DevEnv = "dev"
	StgEnv = "stg"
	PrdEnv = "prd"

	rollbackTimeout = 10 * time.Second
)

// ErrAlreadyLoaded is returned when ServiceContext.Load is called more than once.
var ErrAlreadyLoaded = errors.New("sctx: service context already loaded")

// Component is a unit managed by the ServiceContext.
//
// Lifecycle: InitFlags (from NewServiceContext) -> Activate (from Load, in
// registration order) -> Stop (from ServiceContext.Stop, in reverse order).
type Component interface {
	// ID returns a unique identifier; it is also used as the flag prefix.
	ID() string
	// InitFlags registers the component flags on fs. It must not touch
	// flag.CommandLine.
	InitFlags(fs *flag.FlagSet)
	// Activate connects/initialises the component. Components activated
	// earlier can be looked up through sc.
	Activate(ctx context.Context, sc ServiceContext) error
	// Stop releases every resource the component owns. It should honour the
	// ctx deadline.
	Stop(ctx context.Context) error
}

type ServiceContext interface {
	// Load loads the env file, parses flags (args then environment) and
	// activates every component. If a component fails, the components
	// already activated are stopped in reverse order.
	Load(ctx context.Context) error
	// Stop stops activated components in reverse order and joins their errors.
	Stop(ctx context.Context) error
	Get(id string) (Component, bool)
	MustGet(id string) Component
	EnvName() string
	GetName() string
	// FlagSet returns the flag set the components registered on.
	FlagSet() *flag.FlagSet
	// OutEnv writes a commented .env template for every flag to w.
	OutEnv(w io.Writer)
}

type serviceCtx struct {
	name       string
	env        string
	envPrefix  string
	envFile    string
	args       []string
	fs         *flag.FlagSet
	components []Component
	store      map[string]Component
	dupIDs     []string
	nilComp    bool
	emptyID    bool
	loaded     bool
	activated  []Component
}

type Option func(*serviceCtx)

// WithName sets the service name (also used as the flag set name).
func WithName(name string) Option {
	return func(s *serviceCtx) { s.name = name }
}

// WithComponent registers a component. Registering a nil component, an empty
// ID, or two components with the same ID makes Load fail.
func WithComponent(c Component) Option {
	return func(s *serviceCtx) {
		if c == nil {
			s.nilComp = true
			return
		}
		id := c.ID()
		if id == "" {
			s.emptyID = true
			return
		}
		if _, ok := s.store[id]; ok {
			s.dupIDs = append(s.dupIDs, id)
			return
		}
		s.components = append(s.components, c)
		s.store[id] = c
	}
}

// WithFlagSet uses fs instead of a new private flag set.
func WithFlagSet(fs *flag.FlagSet) Option {
	return func(s *serviceCtx) { s.fs = fs }
}

// WithArgs sets the command-line arguments parsed by Load (for example
// os.Args[1:]). By default no arguments are parsed and flags only come from
// the environment, so the service context does not conflict with CLI
// frameworks such as cobra.
func WithArgs(args []string) Option {
	return func(s *serviceCtx) { s.args = args }
}

// WithEnvPrefix sets a prefix for environment variable names
// (e.g. "APP_" maps flag "redis-url" to APP_REDIS_URL).
func WithEnvPrefix(prefix string) Option {
	return func(s *serviceCtx) { s.envPrefix = prefix }
}

// WithEnvFile sets the dotenv file loaded by Load. Default: $ENV_FILE or
// ".env" (a missing default ".env" is ignored).
func WithEnvFile(path string) Option {
	return func(s *serviceCtx) { s.envFile = path }
}

// NewServiceContext creates the service context and registers the flags of
// every component. Flags are parsed by Load.
func NewServiceContext(opts ...Option) ServiceContext {
	sv := &serviceCtx{store: make(map[string]Component)}
	for _, opt := range opts {
		opt(sv)
	}

	if sv.fs == nil {
		sv.fs = flag.NewFlagSet(sv.name, flag.ContinueOnError)
	}
	sv.fs.Usage = usageFunc(sv.name, sv.fs, sv.envPrefix)

	if sv.fs.Lookup("app-env") == nil {
		sv.fs.StringVar(&sv.env, "app-env", DevEnv, "Env for service. Ex: dev | stg | prd")
	}
	for _, c := range sv.components {
		c.InitFlags(sv.fs)
	}

	return sv
}

func (s *serviceCtx) Get(id string) (Component, bool) {
	c, ok := s.store[id]
	return c, ok
}

func (s *serviceCtx) MustGet(id string) Component {
	c, ok := s.Get(id)
	if !ok {
		panic(fmt.Sprintf("sctx: component %q not found", id))
	}
	return c
}

func (s *serviceCtx) Load(ctx context.Context) error {
	if s.loaded {
		return ErrAlreadyLoaded
	}
	s.loaded = true

	if s.nilComp {
		return errors.New("sctx: nil component registered")
	}
	if s.emptyID {
		return errors.New("sctx: component ID must not be empty")
	}
	if len(s.dupIDs) > 0 {
		return fmt.Errorf("sctx: duplicate component ids: %v", s.dupIDs)
	}
	envMap, err := s.loadEnvFile()
	if err != nil {
		return err
	}
	if err := s.fs.Parse(s.args); err != nil {
		return fmt.Errorf("sctx: parse flags: %w", err)
	}
	lookup := func(name string) string {
		if v, ok := os.LookupEnv(name); ok && v != "" {
			return v
		}
		return envMap[name]
	}
	if err := flagenv.ParseSetWithLookup(s.envPrefix, s.fs, lookup); err != nil {
		return fmt.Errorf("sctx: %w", err)
	}
	if v := s.fs.Lookup("app-env"); v != nil {
		s.env = v.Value.String()
	}

	slog.Info("Service context is loading...", slog.String("service", s.name), slog.String("env", s.env))

	for _, c := range s.components {
		if err := c.Activate(ctx, s); err != nil {
			err = fmt.Errorf("sctx: activate %q: %w", c.ID(), err)
			rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
			defer cancel()
			return errors.Join(err, s.Stop(rollbackCtx))
		}
		s.activated = append(s.activated, c)
	}
	return nil
}

func (s *serviceCtx) Stop(ctx context.Context) error {
	slog.Info("Stopping service context")

	var errs []error
	for i := len(s.activated) - 1; i >= 0; i-- {
		c := s.activated[i]
		if err := c.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("sctx: stop %q: %w", c.ID(), err))
		}
	}
	s.activated = nil

	slog.Info("Service context stopped")
	return errors.Join(errs...)
}

func (s *serviceCtx) GetName() string        { return s.name }
func (s *serviceCtx) EnvName() string        { return s.env }
func (s *serviceCtx) FlagSet() *flag.FlagSet { return s.fs }
func (s *serviceCtx) OutEnv(w io.Writer)     { writeSampleEnvs(w, s.fs, s.envPrefix) }

func (s *serviceCtx) loadEnvFile() (map[string]string, error) {
	envFile, explicit := s.envFile, s.envFile != ""
	if !explicit {
		envFile = os.Getenv("ENV_FILE")
		explicit = envFile != ""
	}
	if envFile == "" {
		envFile = ".env"
	}

	if _, err := os.Stat(envFile); err != nil {
		if explicit {
			return nil, fmt.Errorf("sctx: env file %s: %w", envFile, err)
		}
		return nil, nil
	}
	envMap, err := godotenv.Read(envFile)
	if err != nil {
		return nil, fmt.Errorf("sctx: load env file %s: %w", envFile, err)
	}
	return envMap, nil
}
