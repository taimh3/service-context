package ginc

import (
	"context"
	"flag"
	"log/slog"

	"github.com/gin-gonic/gin"
	sctx "github.com/taimaifika/service-context/v2"
)

const (
	defaultPort = 3000
	defaultMode = "debug"
)

type Config struct {
	port    int
	ginMode string
}

type ginEngine struct {
	*Config
	name   string
	id     string
	router *gin.Engine
}

func NewGin(id string) *ginEngine {
	return &ginEngine{
		Config: new(Config),
		id:     id,
	}
}

func (gs *ginEngine) ID() string {
	return gs.id
}

func (gs *ginEngine) Activate(_ context.Context, sv sctx.ServiceContext) error {
	gs.name = sv.GetName()

	if gs.ginMode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	slog.Info("init engine...")
	gs.router = gin.New()

	return nil
}

func (gs *ginEngine) Stop(_ context.Context) error {
	return nil
}

func (gs *ginEngine) InitFlags(fs *flag.FlagSet) {
	if fs.Lookup("gin-port") == nil {
		fs.IntVar(&gs.Config.port, "gin-port", defaultPort, "gin server port. Default 3000")
	}
	if fs.Lookup("gin-mode") == nil {
		fs.StringVar(&gs.Config.ginMode, "gin-mode", defaultMode, "gin mode (debug | release). Default debug")
	}
}

func (gs *ginEngine) GetPort() int {
	return gs.port
}

func (gs *ginEngine) GetRouter() *gin.Engine {
	return gs.router
}
