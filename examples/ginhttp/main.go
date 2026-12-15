package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/ginc"
	"github.com/taimaifika/service-context/v2/component/ginc/middleware"
)

func main() {
	const compId = "gin"

	serviceCtx := sctx.NewServiceContext(
		sctx.WithName("simple-gin-http"),
		sctx.WithComponent(ginc.New(compId)),
	)

	if err := serviceCtx.Load(context.Background()); err != nil {
		log.Fatal(err)
	}

	comp := sctx.MustGetAs[*ginc.Component](serviceCtx, compId)

	router := comp.Router()
	router.Use(
		gin.Logger(),
		middleware.CORS(middleware.CORSConfig{AllowOrigins: []string{"*"}}),
		gin.Recovery(),
	)

	// Demo serve a handler with service-context
	router.GET("/demo", demoHdl(serviceCtx))

	if err := comp.Start(); err != nil {
		log.Fatal(err)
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
	slog.Info("Server exited")
}

func demoHdl(serviceCtx sctx.ServiceContext) gin.HandlerFunc {
	return func(c *gin.Context) {
		slog.Info("demo handler called", slog.String("service", serviceCtx.GetName()), slog.String("env", serviceCtx.EnvName()))

		c.JSON(http.StatusOK, gin.H{"data": true})
	}
}
