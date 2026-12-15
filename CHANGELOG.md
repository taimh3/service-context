# Changelog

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
