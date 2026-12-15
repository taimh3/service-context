# service-context

Component lifecycle (flags/env → activate → graceful stop) for Go services,
with ready-made components: gin, gorm, redis, mongodb, scylladb, kafka, http
client, jwt, slog and OpenTelemetry.

## Install

```bash
go get github.com/taimaifika/service-context/v2
```

Upgrading from v1: see [MIGRATION.md](MIGRATION.md).

## Usage

```go
sc := sctx.NewServiceContext(
	sctx.WithName("my-svc"),
	sctx.WithComponent(slogc.New("slog")),
	sctx.WithComponent(otelc.New("otel")),
	sctx.WithComponent(gormc.New("db", gormc.WithDriver("postgres"))),
	sctx.WithComponent(ginc.New("gin")),
)
if err := sc.Load(context.Background()); err != nil { // .env → flags/env → Activate
	log.Fatal(err)
}

db := sctx.MustGetAs[*gormc.Component](sc, "db").GetDB()
gin := sctx.MustGetAs[*ginc.Component](sc, "gin")
gin.Router().GET("/ping", ping(db))
if err := gin.Start(); err != nil {
	log.Fatal(err)
}

ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
<-ctx.Done()

shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
_ = sc.Stop(shutdown) // reverse order: gin drains, db closes, otel flushes last
```

- Every flag is prefixed with the component ID (`-db-dsn`, `-gin-port`) and
  can be set from the environment (`DB_DSN`, `GIN_PORT`); `sc.OutEnv(os.Stdout)`
  prints a `.env` template. Command-line flags are parsed only with
  `sctx.WithArgs(os.Args[1:])`.
- Writing your own component: implement `sctx.Component`
  (`ID`, `InitFlags(*flag.FlagSet)`, `Activate(ctx, sc)`, `Stop(ctx)`).
- Runnable examples live in [examples/](examples/).

## Observability (slogc + otelc)

Register `slogc` before `otelc`; with OTLP log export enabled, logs go to stdout **and** the collector at the same level, and stdout records carry `trace_id`/`span_id`.

```go
// router.Use(otelgin.Middleware(name), middleware.Recovery(sc), middleware.Logger())
```

| Env | Values |
|---|---|
| `SLOG_LOG_LEVEL` | `debug` \| `info` \| `warn` \| `error` |
| `SLOG_LOG_FORMAT` | `json` \| `text` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http(s)://host:port`, or `console` for stdout exporters |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` \| `http` \| `http/protobuf` |
| `OTEL_TRACES_SAMPLER_RATIO` | `0`..`1` (parent-based), default `1` |
| `OTEL_METRIC_EXPORT_INTERVAL` | duration, default `1m` |

See [CHANGELOG.md](CHANGELOG.md).
