package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

type PrintInfo struct {
	ClientIP  string        `json:"client_ip"`
	Status    int           `json:"status"`
	Method    string        `json:"method"`
	Path      string        `json:"path"`
	Latency   time.Duration `json:"latency"`
	UserAgent string        `json:"user_agent"`
	// Deprecated: headers are no longer logged because they may carry credentials.
	Header string `json:"header"`
}

// Logger logs one structured slog record per request.
//
// It logs with the request context, so trace_id/span_id are attached when the
// slog handler supports it (see slogc). Request headers are not logged.
// Level: 5xx -> Error, 4xx -> Warn, otherwise Info.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}

		attrs := []slog.Attr{
			slog.String("client_ip", c.ClientIP()),
			slog.Int("http_code", status),
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.String("route", c.FullPath()),
			slog.Float64("latency_ms", float64(time.Since(start).Microseconds())/1000),
			slog.String("user_agent", c.Request.UserAgent()),
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, slog.String("errors", c.Errors.String()))
		}

		slog.LogAttrs(c.Request.Context(), level, "Request", attrs...)
	}
}
