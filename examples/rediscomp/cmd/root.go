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

	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/ginc"
	"github.com/taimaifika/service-context/v2/component/ginc/middleware"
	"github.com/taimaifika/service-context/v2/component/otelc"
	"github.com/taimaifika/service-context/v2/component/redisc"
	"github.com/taimaifika/service-context/v2/component/slogc"
	"github.com/taimaifika/service-context/v2/core"
	"github.com/taimaifika/service-context/v2/examples/rediscomp/common"
	composer "github.com/taimaifika/service-context/v2/examples/rediscomp/components"
)

var serviceContextName = "service-context-redis"

func newServiceCtx() sctx.ServiceContext {
	return sctx.NewServiceContext(
		sctx.WithComponent(slogc.New("slog")),
		sctx.WithComponent(otelc.New("otel")),
		sctx.WithComponent(ginc.New("gin")),
		sctx.WithComponent(redisc.New(common.KeyCompRedis)),
	)
}

var rootCmd = &cobra.Command{
	Use:   "app",
	Short: "Start redis service",
	Run: func(cmd *cobra.Command, args []string) {
		serviceCtx := newServiceCtx()

		if err := serviceCtx.Load(context.Background()); err != nil {
			slog.Error("load service context error", "error", err)
			panic(err)
		}

		// Initialize global error context
		core.InitGlobalErrorContext()

		redisComp := sctx.MustGetAs[*redisc.Component](serviceCtx, common.KeyCompRedis)
		ginComp := sctx.MustGetAs[*ginc.Component](serviceCtx, common.KeyCompGIN)
		redis := redisComp.Client()

		router := ginComp.Router()
		// middlewares
		router.Use(
			middleware.Logger(),
			middleware.CORS(middleware.CORSConfig{AllowOrigins: []string{"*"}}),
			middleware.Recovery(serviceCtx),
			otelgin.Middleware(serviceContextName),
		)

		// health check
		router.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})

		// test redis connection (legacy endpoint)
		router.GET("/redis/test", func(c *gin.Context) {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
			defer cancel()

			// set test data
			err := redis.Set(ctx, "test_connection_key", "data 123123", 0).Err()
			if err != nil {
				slog.Error("set data error", "error", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}

			// get test data
			result, err := redis.Get(ctx, "test_connection_key").Result()
			if err != nil {
				slog.Error("get data error", "error", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}

			c.JSON(http.StatusOK, gin.H{"result": result})
		})

		// Cache service using composer pattern
		cacheApiService := composer.ComposeCacheApiService(serviceCtx)
		cache := router.Group("/cache")
		{
			cache.POST("", cacheApiService.SetCacheHandler())           // Set cache
			cache.GET("/:key", cacheApiService.GetCacheHandler())       // Get cache by key
			cache.DELETE("/:key", cacheApiService.DeleteCacheHandler()) // Delete cache by key
			cache.HEAD("/:key", cacheApiService.ExistsCacheHandler())   // Check if key exists
			cache.GET("", cacheApiService.ListKeysHandler())            // List keys (with optional pattern query)
		}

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

func Execute() {
	rootCmd.AddCommand(outEnvCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
