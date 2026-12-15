# Changelog

## v2.0.0 (unreleased)

New module path `github.com/taimaifika/service-context/v2`. Full upgrade guide: [MIGRATION.md](MIGRATION.md).

### Changed (breaking)
- **core**: `Component` methods take a context and a private `*flag.FlagSet` (`InitFlags(fs)`, `Activate(ctx, sc)`, `Stop(ctx)`); `Load(ctx)`/`Stop(ctx)`; `OutEnv(io.Writer)`; `flagenv.Prefix`/`flagenv.Parse` replaced by `WithEnvPrefix` and an error-returning `flagenv.ParseSet`.
- **components**: every component exports `Component` with `New(id, opts...)`; every flag is prefixed with the component ID; options now set flag defaults instead of being overwritten by them.
- **redisc**: standalone `localhost:6379` is the default (was cluster mode with placeholder hosts).
- **httpc**: `Do(ctx, Request, out)` replaces `MakeRequest`/`MakeRequestWithProxy`.
- **ginc**: the component owns the `http.Server` (`Start`, graceful `Stop`); `middleware.CORS(CORSConfig)` replaces `AllowCORS`.

### Fixed
- **core**: `Stop` ran in registration order and returned on the first error; it now runs in reverse order and joins all errors. A failing `Activate` stops the components already activated. Flag parse errors are returned instead of ignored. Duplicate component IDs fail `Load`.
- **gormc**: the "keep default transaction" flag was passed inverted to `SkipDefaultTransaction`; pool settings were skipped in debug/trace log levels; `Stop` did not close the database.
- **httpc**: a new `http.Transport` was created for every proxied request; response bodies leaked when reading failed; transport errors were not recorded on spans.
- **kafkac**: consumer groups ignored SASL settings.
- **mongodbc**, **scylladbc**: `Stop` did not disconnect/close.
- **mongodbc**, **redisc**: startup pings had no timeout.

### Security
- **jwtc**: removed the built-in default secret (it passed the 32-byte check); a secret is now required. Tokens are restricted to HS256 and must carry `exp`.
- **ginc/middleware**: `AllowCORS` sent `Access-Control-Allow-Origin: *` with `Allow-Credentials: true`; `CORS` allow-lists origins and only sends credentials to explicit ones.
- **kafkac**: message keys/values are no longer logged.

### Added
- `sctx.GetAs[T]` / `MustGetAs[T]`, `WithArgs`, `WithFlagSet`, `WithEnvFile`, `WithEnvPrefix`.
- **kafkac**: trace context propagation through message headers (`ContextFromMessage`), TLS and version flags.
- **jwtc**: issuer, audience and leeway; **mongodbc**: `-<id>-database`; **scylladbc**: consistency and local DC; **httpc**: max idle conns per host, response size limit.

## v1.8.0

### Fixed
- **otelc**: `OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf` (the standard OTel value) was treated as gRPC. Protocol is now normalized: `grpc`, `http`, `http/protobuf`; any other value fails `Activate`.
- **otelc**: `Stop()` panicked when otel was disabled. It is now a no-op in that case, uses a 5s timeout and returns the shutdown error.
- **otelc**: enabling OTLP log export replaced the slog default handler, so logs disappeared from stdout and `SLOG_LOG_LEVEL` was ignored. Records now go to both the existing handler (e.g. slogc stdout) and OTLP, with the same level.
- **slogc**: invalid log level/format now fails `Activate` instead of silently falling back to debug (help text said `warm`). `warning` is accepted as `warn`. `SetLogFormat` uses its argument.
- **gormc**: the OpenTelemetry plugin was re-registered on every `GetDB()` call; it is now registered once in `Activate`.

### Security
- **ginc/middleware**: `Recovery` no longer writes request headers (Authorization, Cookie, ...) into span attributes, and `Logger` no longer logs headers.
- **gormc**: SQL query variables are excluded from `db.statement` span attributes by default. Opt in with `-<prefix>db-plugin-open-telemetry-query-vars`.

### Added
- **slogc**: `trace_id` / `span_id` of the active span are added to every log record (`NewTraceHandler`), use `slog.*Context` to get them. `ParseLogLevel` helper.
- **otelc**: `-otel-traces-sampler-ratio` (parent-based ratio sampler, default 1) and `-otel-metric-export-interval` (default 1m).
- **ginc/middleware**: `Recovery` records the panic on the current request span (exception event + Error status). `Logger` logs route, latency_ms, user agent and errors, with level by status (5xx Error, 4xx Warn).

### Changed
- **otelc**: trace batch timeout and metric interval use SDK defaults (5s / 1m) instead of demo values (1s / 3s).

### Upgrade notes
- Register `slogc` **before** `otelc` so OTLP log export is layered on top of the stdout logger.
- Install middlewares in this order so panics are reported on the request span:
  ```go
  router.Use(otelgin.Middleware(name), middleware.Recovery(sc), middleware.Logger(), middleware.AllowCORS())
  ```
- `PrintInfo.Header` is deprecated and unused.
