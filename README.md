# service-context

## Install to your go project
```bash
go get github.com/taimaifika/service-context
```

## Observability (slogc + otelc)

Register `slogc` before `otelc`; with OTLP log export enabled, logs go to stdout **and** the collector at the same level, and stdout records carry `trace_id`/`span_id`.

```go
sctx.NewServiceContext(
	sctx.WithComponent(slogc.NewSlogComponent()),
	sctx.WithComponent(otelc.NewOtel("otel")),
)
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
