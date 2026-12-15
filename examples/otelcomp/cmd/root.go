package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/ginc"
	"github.com/taimaifika/service-context/v2/component/otelc"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func newServiceCtx() sctx.ServiceContext {
	return sctx.NewServiceContext(
		sctx.WithName("service-context-otelcomp"),
		sctx.WithComponent(ginc.New("gin")),
		sctx.WithComponent(otelc.New("otel")),
	)
}

var rootCmd = &cobra.Command{
	Use:   "app",
	Short: "Start GIN-HTTP service",
	Run: func(cmd *cobra.Command, args []string) {
		serviceCtx := newServiceCtx()

		if err := serviceCtx.Load(context.Background()); err != nil {
			slog.Error("failed to load service context", slog.Any("error", err))
			os.Exit(1)
		}

		comp := sctx.MustGetAs[*ginc.Component](serviceCtx, "gin")

		router := comp.Router()

		router.Use(gin.Recovery(), gin.Logger(), otelgin.Middleware(serviceCtx.GetName()))

		router.GET("/ping", func(c *gin.Context) {
			ctx := c.Request.Context()
			slog.InfoContext(ctx, "ping request received",
				slog.String("client_ip", c.ClientIP()),
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
			)
			slog.WarnContext(ctx, "this is a warning test log to verify otel logs")
			slog.ErrorContext(ctx, "this is an error test log to verify otel logs", slog.Int("status_code", http.StatusOK))

			// Set status code on the span
			span := trace.SpanFromContext(ctx)
			span.SetStatus(codes.Ok, "ping success")

			c.JSON(http.StatusOK, gin.H{"data": "pong"})
		})

		if err := comp.Start(); err != nil {
			slog.Error("start http server", slog.Any("error", err))
			os.Exit(1)
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		select {
		case <-ctx.Done():
		case err := <-comp.Err():
			slog.Error("http server stopped", slog.Any("error", err))
		}

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := serviceCtx.Stop(shutdownCtx); err != nil {
			slog.Error("stop service context", slog.Any("error", err))
		}
		slog.Info("server exited")
	},
}

// getHostname returns the hostname of the machine
func getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		slog.Error("failed to get hostname", slog.Any("error", err))
		os.Exit(1)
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
