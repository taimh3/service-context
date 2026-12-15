package main

import (
	"context"
	"log"

	sctx "github.com/taimaifika/service-context/v2"
)

type CanGetValue interface {
	GetValue() string
}

func main() {
	const compId = "foo"

	serviceCtx := sctx.NewServiceContext(
		sctx.WithName("simple-component"),
		sctx.WithComponent(NewSimpleComponent(compId)),
	)

	if err := serviceCtx.Load(context.Background()); err != nil {
		log.Fatal(err)
	}

	comp := sctx.MustGetAs[CanGetValue](serviceCtx, compId)

	log.Println(comp.GetValue())

	if err := serviceCtx.Stop(context.Background()); err != nil {
		log.Fatal(err)
	}
}
