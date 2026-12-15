package main

import (
	"context"
	"flag"

	sctx "github.com/taimaifika/service-context/v2"
)

type simpleComponent struct {
	id    string
	value string
}

func NewSimpleComponent(id string) *simpleComponent {
	return &simpleComponent{id: id}
}

func (s *simpleComponent) ID() string {
	return s.id
}

func (s *simpleComponent) InitFlags(fs *flag.FlagSet) {
	fs.StringVar(&s.value, "simple-value", "demo", "Value in string")
}

func (s *simpleComponent) Activate(_ context.Context, _ sctx.ServiceContext) error {
	return nil
}

func (s *simpleComponent) Stop(_ context.Context) error {
	return nil
}

func (s *simpleComponent) GetValue() string {
	return s.value
}
