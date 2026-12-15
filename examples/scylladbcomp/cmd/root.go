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
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel"

	"github.com/taimaifika/service-context/v2/examples/scylladbcomp/common"
	"github.com/taimaifika/service-context/v2/examples/scylladbcomp/composer"

	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/ginc"
	"github.com/taimaifika/service-context/v2/component/ginc/middleware"
	"github.com/taimaifika/service-context/v2/component/otelc"
	"github.com/taimaifika/service-context/v2/component/scylladbc"
	"github.com/taimaifika/service-context/v2/component/slogc"
)

const serviceName = "simple-clean-architecture"

func newServiceCtx() sctx.ServiceContext {
	return sctx.NewServiceContext(
		sctx.WithName(serviceName),
		sctx.WithComponent(slogc.New("slog")),
		sctx.WithComponent(otelc.New(common.KeyCompOtel)),
		sctx.WithComponent(ginc.New(common.KeyCompGin)),
		sctx.WithComponent(scylladbc.New(common.KeyCompScylla)),

		sctx.WithComponent(NewConfig()),
	)
}

var rootCmd = &cobra.Command{
	Use:   "app",
	Short: "Start service",
	Run: func(cmd *cobra.Command, args []string) {
		serviceCtx := newServiceCtx()

		if err := serviceCtx.Load(context.Background()); err != nil {
			slog.Error("Service context load error", "error", err)
			panic(err)
		}

		// Load Gin component
		ginComp := sctx.MustGetAs[*ginc.Component](serviceCtx, common.KeyCompGin)

		router := ginComp.Router()
		router.Use(
			middleware.CORS(middleware.CORSConfig{AllowOrigins: []string{"*"}}),
			otelgin.Middleware(
				serviceCtx.GetName(),
				otelgin.WithTracerProvider(otel.GetTracerProvider()),
				otelgin.WithFilter(func(req *http.Request) bool {
					// Skip tracing for /ping endpoints
					return req.URL.Path != "/ping"
				}),
			),
		)

		router.GET("/ping", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"message": "pong"})
		})

		// Example routes
		v1 := router.Group("/v1")
		exampleRoutes(v1, serviceCtx)

		if err := ginComp.Start(); err != nil {
			slog.Error("start http server", slog.Any("error", err))
			os.Exit(1)
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		select {
		case <-ctx.Done():
		case err := <-ginComp.Err():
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

// exampleRoutes is an example of how to define routes (task management)
func exampleRoutes(router *gin.RouterGroup, serviceCtx sctx.ServiceContext) {

	taskApiService := composer.ComposeTaskApiService(serviceCtx)

	// scylla
	scyllaTaskHandler := router.Group("/scylla/tasks")
	{
		scyllaTaskHandler.GET("", taskApiService.ScyllaListTaskHdl())
		scyllaTaskHandler.POST("", taskApiService.ScyllaCreateTaskHdl())
		scyllaTaskHandler.GET("/:task-id", taskApiService.ScyllaGetTaskHdl())
		scyllaTaskHandler.PATCH("/:task-id", taskApiService.ScyllaUpdateTaskHdl())
		scyllaTaskHandler.DELETE("/:task-id", taskApiService.ScyllaDeleteTaskHdl())
	}

	scyllaPersonHandler := router.Group("/scylla/persons")
	{
		scyllaPersonHandler.POST("", taskApiService.ScyllaCreatePersonHdl())
		scyllaPersonHandler.GET("", taskApiService.ScyllaListPersonHdl())
	}
}

func Execute() {
	rootCmd.AddCommand(outEnvCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
