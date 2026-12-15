# Migrating from v1 to v2

v2 is a new major version with a new module path. v1 keeps receiving
critical fixes only.

```bash
go get github.com/taimaifika/service-context/v2
```

Replace every import `github.com/taimaifika/service-context` with
`github.com/taimaifika/service-context/v2` (sub-packages included).

## 1. Service context

| v1 | v2 |
|---|---|
| `sc.Load()` | `sc.Load(ctx)` — loads the env file, parses flags, then activates components. Parse errors are returned (they used to be ignored). If an `Activate` fails, the components already activated are stopped. |
| `sc.Stop()` | `sc.Stop(ctx)` — stops components in **reverse** registration order, keeps going after an error and returns all errors joined. Pass a context with a deadline: it bounds graceful shutdown. |
| `sc.MustGet(id).(MyIface)` | `sctx.MustGetAs[*ginc.Component](sc, id)` (or `GetAs` to get an error). Components export their types, so the helper interfaces are no longer needed. |
| `Get`/`MustGet` return `interface{}` | they return `sctx.Component` |
| `sc.OutEnv()` | `sc.OutEnv(os.Stdout)` |
| flags registered on `flag.CommandLine` | each service context owns a `*flag.FlagSet` (`sc.FlagSet()`); use `sctx.WithFlagSet(fs)` to supply one |
| `flagenv.Prefix = "APP_"` | `sctx.WithEnvPrefix("APP_")` |
| — | `sctx.WithArgs(os.Args[1:])` parses command-line flags. By default only environment variables are read (same as v1), so CLI frameworks such as cobra keep working. |
| — | `sctx.WithEnvFile(path)`; a missing file is now an error when it was set explicitly (option or `ENV_FILE`). |
| duplicate component IDs were silently ignored | `Load` fails |
| `flagenv.Parse()` called `log.Fatal` | removed; `flagenv.ParseSet(prefix, fs)` returns an error, `flagenv.EnvName(prefix, flag)` is exported |

Graceful shutdown now looks like:

```go
sc := sctx.NewServiceContext(
	sctx.WithName("my-svc"),
	sctx.WithComponent(slogc.New("slog")),
	sctx.WithComponent(otelc.New("otel")),
	sctx.WithComponent(gormc.New("db", gormc.WithDriver("postgres"))),
	sctx.WithComponent(ginc.New("gin")),
)
if err := sc.Load(context.Background()); err != nil {
	log.Fatal(err)
}

gin := sctx.MustGetAs[*ginc.Component](sc, "gin")
gin.Router().GET("/ping", ping)
if err := gin.Start(); err != nil {
	log.Fatal(err)
}

ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
<-ctx.Done()

shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
_ = sc.Stop(shutdown) // gin drains requests, then db closes, then otel flushes
```

## 2. Writing a component

```go
type Component interface {
	ID() string
	InitFlags(fs *flag.FlagSet)                              // was InitFlags()
	Activate(ctx context.Context, sc sctx.ServiceContext) error // was Activate(sc)
	Stop(ctx context.Context) error                          // was Stop()
}
```

Register flags on `fs` (never on the `flag` package), prefix them with the
component ID, and use the current field value as the flag default so
constructor options are not overwritten:

```go
fs.StringVar(&c.url, c.id+"-url", c.url, "...")
```

## 3. Components

Every component now exports `Component` and a `New(id string, opts ...Option)`
constructor, and every flag is prefixed with the component ID. Options set the
flag defaults (in v1 the flag defaults overwrote them). Environment variable =
upper-cased flag name with `-` replaced by `_` (see `OutEnv`).

The tables below use the usual IDs (`gin`, `db`, `jwt`, ...).

### ginc

| v1 | v2 |
|---|---|
| `ginc.NewGin(id)` | `ginc.New(id, opts...)` (`WithPort`, `WithHost`, `WithMode`) |
| `GetRouter()`, `GetPort()` | `Router()`, `Port()` |
| `router.Run(...)` / own `http.Server` | `Start()`; `Stop(ctx)` (called by `sc.Stop`) shuts down gracefully; `Err()`, `Addr()`, `Server()` |
| `-gin-port`, `-gin-mode` (fixed names) | `-<id>-port`, `-<id>-mode` (`debug`\|`release`\|`test`; invalid values fail) |
| — | `-<id>-host`, `-<id>-read-header-timeout` (10s), `-<id>-read-timeout`, `-<id>-write-timeout`, `-<id>-idle-timeout` (120s) |
| `middleware.AllowCORS()` | `middleware.CORS(middleware.CORSConfig{AllowOrigins: []string{"https://app.example.com"}, AllowCredentials: true})`. `"*"` is still possible but is never combined with credentials. |
| `middleware.PrintInfo` | removed |

### gormc

| v1 | v2 |
|---|---|
| `gormc.NewGormDB(id, prefix)` | `gormc.New(id, opts...)` (`WithDSN`, `WithDriver`, `WithMaxOpenConns`, `WithMaxIdleConns`, `WithLogLevel`, `WithOpenTelemetry`); flags use the ID, the prefix argument is gone |
| `-<p>-db-dsn`, `-<p>-db-driver` | `-<id>-dsn`, `-<id>-driver` |
| `-<p>-db-max-conn`, `-<p>-db-max-ide-conn` | `-<id>-max-open-conns`, `-<id>-max-idle-conns` |
| `-<p>-db-max-conn-ide-time=3600` (seconds) | `-<id>-conn-max-idle-time=1h` (duration) |
| `-<p>-db-keep-default-transaction` | `-<id>-skip-default-transaction`. **v1 passed this value inverted**: setting "keep" actually skipped the transaction. Check what you relied on. |
| `-<p>-db-log-level`, `-<p>-db-prepare-stmt` | `-<id>-log-level`, `-<id>-prepare-stmt` |
| `-<p>-db-plugin-open-telemetry[-metrics\|-query-vars]` | `-<id>-otel`, `-<id>-otel-metrics`, `-<id>-otel-query-vars` |
| — | `-<id>-conn-max-lifetime`, `-<id>-ping-timeout` (5s) |

Behaviour: pool settings now apply in every log level (v1 skipped them in
`debug`/`trace`), `Activate` pings the database, `Stop` closes it.

### jwtc

| v1 | v2 |
|---|---|
| `jwtc.NewJWT(id)` | `jwtc.New(id, opts...)` (`WithSecret`, `WithExpiry`, `WithIssuer`, `WithAudience`, `WithLeeway`) |
| `-jwt-secret` with a built-in default | `-<id>-secret`, **required** (≥ 32 bytes). The v1 default was public and passed validation. |
| `-jwt-exp-secs=604800` | `-<id>-expiry=168h` |
| — | `-<id>-issuer`, `-<id>-audience` (set on issue, required on parse when configured), `-<id>-leeway` |

`ParseToken` accepts HS256 only, requires `exp`, and wraps errors with
`jwtc.ErrInvalidToken`.

### httpc

| v1 | v2 |
|---|---|
| `httpc.NewHTTPComponent(id)` | `httpc.New(id, opts...)` (`WithTimeout`, `WithProxy`, `WithMaxIdleConnsPerHost`, `WithMaxResponseBytes`) |
| `GetHttpClient()` | `Client()` |
| `MakeRequest(ctx, method, url, *ReqOption, out)` | `Do(ctx, httpc.Request{Method, URL, Body, Header, Timeout, TraceBody}, out)` |
| `MakeRequestWithProxy(ctx, method, url, proxy, ...)` | register one component per proxy with `-<id>-proxy` / `WithProxy`; the transport is built once and reused |
| `-<id>-max-idle-conn` | `-<id>-max-idle-conns` |
| — | `-<id>-max-idle-conns-per-host` (10), `-<id>-proxy` (empty = `HTTP_PROXY` env), `-<id>-max-response-bytes` (10 MiB) |

Non-2xx responses are not errors (check `Response.StatusCode`); responses are
gzip-decoded transparently now that compression is no longer disabled.

### kafkac

| v1 | v2 |
|---|---|
| `kafkac.NewKafkaComponent(id)` | `kafkac.New(id, opts...)` (`WithBrokers`, `WithSASL`, `WithProducer`) |
| `GetProducer() *sarama.SyncProducer` | `Producer() sarama.SyncProducer` |
| `-<id>-addrs` | `-<id>-brokers` |
| `-<id>-max-wait-time` | `-<id>-timeout` |
| — | `-<id>-version`, `-<id>-client-id`, `-<id>-tls`, `-<id>-tls-insecure-skip-verify` |

`NewConsumerGroup` now uses the same SASL/TLS settings as the producer (v1
ignored them). Produced messages carry the trace context in headers; call
`kafkac.ContextFromMessage(ctx, msg)` in consumers. Message payloads are no
longer logged.

### mongodbc

| v1 | v2 |
|---|---|
| `mongodbc.NewMongoDbComponent(id)` | `mongodbc.New(id, opts...)` (`WithURI`, `WithDatabase`, `WithOpenTelemetry`) |
| `GetMongoClient()` | `Client()` |
| `GetDatabase()`, `GetCollection(name)`, `GetDatabaseName()` | `Database()`, `Collection(name)`, `DatabaseName()` |
| `GetDatabaseWithName`, `GetCollectionWithDatabase` | `Client().Database(name)[.Collection(c)]` |
| `-<id>-url` | `-<id>-uri` |
| database name = `-<id>-auth-source` | new `-<id>-database`; falls back to `-<id>-auth-source` when empty |
| `-<id>-otel-command-attribute-disabled=true` | `-<id>-otel-capture-commands=false` |
| `-<id>-auth-mechanism=SCRAM-SHA-256` | default empty (negotiated) |

`Stop` now disconnects the client.

### redisc

| v1 | v2 |
|---|---|
| `redisc.NewRedisComponent(id, opts...)` | `redisc.New(id, opts...)` |
| `GetRedis()`, `GetStandaloneClient()`, `GetUniversalClient()` | `Client() redis.UniversalClient` |
| `WithURL`, `WithIsCluster`, `WithOpenTelemetry*` | `WithAddrs`, `WithCluster`, `WithOpenTelemetry(traces, metrics)` |
| `-<id>-url` (default fake cluster hosts) | `-<id>-addrs` (default `localhost:6379`) |
| `-<id>-is-cluster=true` | `-<id>-cluster=false` — **standalone is now the default** |
| `-<id>-is-otel`, `-<id>-is-otel-traces`, `-<id>-is-otel-metrics` | `-<id>-otel-traces`, `-<id>-otel-metrics` |
| — | `-<id>-ping-timeout` (5s) |

### scylladbc

| v1 | v2 |
|---|---|
| `scylladbc.NewScyllaDbComponent(id)` | `scylladbc.New(id, opts...)` (`WithHosts`, `WithKeyspace`, `WithLocalDC`) |
| `CreateSession()`, `CreateSessionWithGoCqlX()`, `GetCluster()` | `Session()`, `SessionX()` — one shared session opened in `Activate` and closed by `Stop`; do not close it yourself |
| `-<id>-keyspace-num-conns` | `-<id>-num-conns` |
| `-<id>-keyspace-disable-initial-host-lookup=true` | `-<id>-disable-initial-host-lookup=false` (peers are discovered) |
| `-<id>-keyspace-class`, `-<id>-keyspace-replication-factor` | removed (they were never used) |
| — | `-<id>-consistency` (`LOCAL_QUORUM`), `-<id>-local-dc` |

If your service uses `scylladbc`, keep this `replace` in your own `go.mod`
(Go ignores `replace` directives in dependency modules):

```go
replace github.com/gocql/gocql => github.com/scylladb/gocql v1.15.2
```

### slogc / otelc

| v1 | v2 |
|---|---|
| `slogc.NewSlogComponent()` | `slogc.New("slog", opts...)` (`WithLevel`, `WithFormat`, `WithSource`, `WithOutput`); flag names unchanged for ID `slog` |
| `otelc.NewOtel(id, opts...)`, `WithPrefix` | `otelc.New(id, opts...)`; flags use the ID (unchanged for ID `otel`) |
