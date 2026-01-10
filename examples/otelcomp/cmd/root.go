package cmd

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
	sctx "github.com/taimaifika/service-context"
	"github.com/taimaifika/service-context/component/ginc"
	"github.com/taimaifika/service-context/component/otelc"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel"
)

func newServiceCtx() sctx.ServiceContext {
	return sctx.NewServiceContext(
		sctx.WithName("otel-component"),
		sctx.WithComponent(ginc.NewGin("gin")),
		sctx.WithComponent(otelc.NewOtel("otel")),
	)
}

type GINComponent interface {
	GetPort() int
	GetRouter() *gin.Engine
}

var rootCmd = &cobra.Command{
	Use:   "app",
	Short: "Start GIN-HTTP service",
	Run: func(cmd *cobra.Command, args []string) {
		serviceCtx := newServiceCtx()

		if err := serviceCtx.Load(); err != nil {
			log.Fatal(err)
		}

		comp := serviceCtx.MustGet("gin").(GINComponent)

		router := comp.GetRouter()

		router.Use(gin.Recovery(), gin.Logger(), otelgin.Middleware(getHostname()))

		router.GET("/ping", func(c *gin.Context) {
			// add span here
			ctx, span := otel.Tracer("example-service").Start(c, "ping-operation")
			defer span.End()

			span.AddEvent("ping-received")

			// metrics
			meter := otel.Meter("example-service")
			counter, _ := meter.Int64Counter("ping.requests")
			counter.Add(ctx, 1)

			// logs
			spanCtx := span.SpanContext()
			slog.InfoContext(ctx, "ping received",
				slog.String("trace_id", spanCtx.TraceID().String()),
				slog.String("span_id", spanCtx.SpanID().String()),
			)

			c.JSON(http.StatusOK, gin.H{"data": "pong"})
		})

		if err := router.Run(fmt.Sprintf(":%d", comp.GetPort())); err != nil {
			log.Fatal(err)
		}
	},
}

// getHostname returns the hostname of the machine
func getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		log.Fatal(err)
	}
	return hostname
}

func Execute() {
	rootCmd.AddCommand(outEnvCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
