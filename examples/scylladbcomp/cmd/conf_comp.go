package cmd

import (
	"context"
	"flag"

	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/examples/scylladbcomp/common"
)

type config struct {
}

func NewConfig() *config {
	return &config{}
}

func (c *config) ID() string {
	return common.KeyCompConf
}

func (c *config) InitFlags(_ *flag.FlagSet) {
}

func (c *config) Activate(_ context.Context, _ sctx.ServiceContext) error {
	return nil
}

func (c *config) Stop(_ context.Context) error {
	return nil
}
