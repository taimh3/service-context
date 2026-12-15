package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	sctx "github.com/taimaifika/service-context/v2"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type CanGetStatusCode interface {
	StatusCode() int
}

// Recovery turns panics into JSON error responses.
//
// Install it after otelgin so the panic is recorded on the request span and
// otelgin sees the final status code:
//
//	router.Use(otelgin.Middleware(name), middleware.Recovery(sc), ...)
//
// Request headers are intentionally not recorded (they may carry credentials).
func Recovery(serviceCtx sctx.ServiceContext) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}

			ctx := c.Request.Context()
			span := trace.SpanFromContext(ctx)
			if !span.SpanContext().IsValid() {
				// No request span (otelgin not installed): create one to keep the panic visible.
				var s trace.Span
				ctx, s = otel.Tracer("gin.middleware.recovery").Start(ctx, "Recovery")
				defer s.End()
				span = s
			}

			panicErr := fmt.Errorf("panic: %v", rec)
			span.RecordError(panicErr, trace.WithStackTrace(true))
			span.SetStatus(codes.Error, "panic recovered")
			span.SetAttributes(
				attribute.String("http.request.method", c.Request.Method),
				attribute.String("http.route", c.FullPath()),
			)

			status := http.StatusInternalServerError
			if appErr, ok := rec.(CanGetStatusCode); ok {
				status = appErr.StatusCode()
				c.AbortWithStatusJSON(status, appErr)
			} else {
				c.AbortWithStatusJSON(status, gin.H{
					"code":    http.StatusInternalServerError,
					"status":  "internal server error",
					"message": "something went wrong, please try again or contact supporters",
				})
			}

			logPanic(ctx, c, status, panicErr)
		}()
		c.Next()
	}
}

func logPanic(ctx context.Context, c *gin.Context, status int, err error) {
	slog.ErrorContext(ctx, "gin middleware recovered from panic",
		slog.Any("error", err),
		slog.String("method", c.Request.Method),
		slog.String("route", c.FullPath()),
		slog.Int("status", status),
	)
}
