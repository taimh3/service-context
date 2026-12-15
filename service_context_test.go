package sctx

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type dummyComponent struct {
	id          string
	value       string
	activateErr error
	stopErr     error
	log         *[]string
}

func (d *dummyComponent) ID() string { return d.id }

func (d *dummyComponent) InitFlags(fs *flag.FlagSet) {
	fs.StringVar(&d.value, d.id+"-value", "default", "dummy value")
}

func (d *dummyComponent) Activate(context.Context, ServiceContext) error {
	if d.log != nil {
		*d.log = append(*d.log, "activate:"+d.id)
	}
	return d.activateErr
}

func (d *dummyComponent) Stop(context.Context) error {
	if d.log != nil {
		*d.log = append(*d.log, "stop:"+d.id)
	}
	return d.stopErr
}

func TestServiceContextLifecycle(t *testing.T) {
	comp := &dummyComponent{id: "dummy"}

	sv := NewServiceContext(
		WithName("test-app"),
		WithComponent(comp),
		WithEnvFile(""),
	)

	if sv.GetName() != "test-app" {
		t.Fatalf("expected name 'test-app', got '%s'", sv.GetName())
	}

	if err := sv.Load(context.Background()); err != nil {
		t.Fatalf("Load error: %v", err)
	}

	if sv.EnvName() != DevEnv {
		t.Fatalf("expected default env '%s', got '%s'", DevEnv, sv.EnvName())
	}

	if got, ok := sv.Get("dummy"); !ok || got != comp {
		t.Fatal("expected to find dummy component")
	}
	if sv.MustGet("dummy") != comp {
		t.Fatal("expected MustGet to return the component")
	}

	if err := sv.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestFlagsFromArgsAndEnv(t *testing.T) {
	t.Setenv("APP_A_VALUE", "from-env")
	t.Setenv("APP_APP_ENV", PrdEnv)

	a := &dummyComponent{id: "a"}
	b := &dummyComponent{id: "b"}
	sv := NewServiceContext(
		WithComponent(a),
		WithComponent(b),
		WithEnvPrefix("APP_"),
		WithArgs([]string{"-b-value=from-arg"}),
	)
	if err := sv.Load(context.Background()); err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if a.value != "from-env" || b.value != "from-arg" {
		t.Fatalf("got a=%q b=%q", a.value, b.value)
	}
	if sv.EnvName() != PrdEnv {
		t.Fatalf("expected env %q, got %q", PrdEnv, sv.EnvName())
	}
}

func TestFlagsDoNotTouchCommandLine(t *testing.T) {
	NewServiceContext(WithComponent(&dummyComponent{id: "isolated"}))
	if flag.CommandLine.Lookup("isolated-value") != nil {
		t.Fatal("component flag registered on flag.CommandLine")
	}
}

func TestLoadReturnsParseErrors(t *testing.T) {
	sv := NewServiceContext(
		WithComponent(&dummyComponent{id: "a"}),
		WithArgs([]string{"-unknown-flag"}),
	)
	sv.FlagSet().SetOutput(&bytes.Buffer{})
	if err := sv.Load(context.Background()); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestStopReverseOrderAndJoinErrors(t *testing.T) {
	var log []string
	errA := errors.New("a failed")
	errB := errors.New("b failed")
	sv := NewServiceContext(
		WithComponent(&dummyComponent{id: "a", log: &log, stopErr: errA}),
		WithComponent(&dummyComponent{id: "b", log: &log, stopErr: errB}),
		WithComponent(&dummyComponent{id: "c", log: &log}),
	)
	if err := sv.Load(context.Background()); err != nil {
		t.Fatalf("Load error: %v", err)
	}

	err := sv.Stop(context.Background())
	if !errors.Is(err, errA) || !errors.Is(err, errB) {
		t.Fatalf("expected both stop errors, got %v", err)
	}
	want := "activate:a,activate:b,activate:c,stop:c,stop:b,stop:a"
	if got := strings.Join(log, ","); got != want {
		t.Fatalf("lifecycle order\n got %s\nwant %s", got, want)
	}
}

func TestLoadRollsBackOnActivateError(t *testing.T) {
	var log []string
	boom := errors.New("boom")
	sv := NewServiceContext(
		WithComponent(&dummyComponent{id: "a", log: &log}),
		WithComponent(&dummyComponent{id: "b", log: &log, activateErr: boom}),
		WithComponent(&dummyComponent{id: "c", log: &log}),
	)

	err := sv.Load(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("expected activate error, got %v", err)
	}
	want := "activate:a,activate:b,stop:a"
	if got := strings.Join(log, ","); got != want {
		t.Fatalf("lifecycle order\n got %s\nwant %s", got, want)
	}
}

func TestDuplicateComponentID(t *testing.T) {
	// The second component is not registered, so InitFlags does not panic on
	// the duplicated flag name.
	sv := NewServiceContext(
		WithComponent(&dummyComponent{id: "a"}),
		WithComponent(&dummyComponent{id: "a"}),
	)
	if err := sv.Load(context.Background()); err == nil {
		t.Fatal("expected duplicate id error")
	}
}

func TestGetAs(t *testing.T) {
	comp := &dummyComponent{id: "a"}
	sv := NewServiceContext(WithComponent(comp))

	got, err := GetAs[*dummyComponent](sv, "a")
	if err != nil || got != comp {
		t.Fatalf("GetAs = %v, %v", got, err)
	}
	if _, err := GetAs[*dummyComponent](sv, "missing"); err == nil {
		t.Fatal("expected not found error")
	}
	if _, err := GetAs[interface{ Missing() }](sv, "a"); err == nil {
		t.Fatal("expected type error")
	}
	if MustGetAs[Component](sv, "a") != comp {
		t.Fatal("MustGetAs returned wrong component")
	}
}

func TestOutEnv(t *testing.T) {
	sv := NewServiceContext(WithComponent(&dummyComponent{id: "a"}), WithEnvPrefix("APP_"))
	var buf bytes.Buffer
	sv.OutEnv(&buf)
	if !strings.Contains(buf.String(), `#APP_A_VALUE="default"`) {
		t.Fatalf("unexpected OutEnv output:\n%s", buf.String())
	}
}

type secretComponent struct {
	id     string
	secret string
}

func (s *secretComponent) ID() string { return s.id }
func (s *secretComponent) InitFlags(fs *flag.FlagSet) {
	SecretVar(fs, &s.secret, s.id+"-secret", s.secret, "secret value")
}
func (s *secretComponent) Activate(context.Context, ServiceContext) error { return nil }
func (s *secretComponent) Stop(context.Context) error                     { return nil }

func TestSecretVarRedactedFromOutEnvAndUsage(t *testing.T) {
	const val = "super-secret-value"
	comp := &secretComponent{id: "jwt", secret: val}
	sv := NewServiceContext(WithComponent(comp), WithEnvPrefix("APP_"))

	var outEnv bytes.Buffer
	sv.OutEnv(&outEnv)
	if strings.Contains(outEnv.String(), val) {
		t.Fatalf("OutEnv leaked secret:\n%s", outEnv.String())
	}
	if !strings.Contains(outEnv.String(), "#APP_JWT_SECRET=\n") {
		t.Fatalf("expected empty secret line in OutEnv:\n%s", outEnv.String())
	}

	var usage bytes.Buffer
	sv.FlagSet().SetOutput(&usage)
	sv.FlagSet().Usage()
	if strings.Contains(usage.String(), val) {
		t.Fatalf("Usage leaked secret:\n%s", usage.String())
	}

	if err := sv.Load(context.Background()); err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if comp.secret != val {
		t.Fatalf("secret overwritten: got %q, want %q", comp.secret, val)
	}
}

func TestLoadGuardsNilEmptyAndDoubleLoad(t *testing.T) {
	if err := NewServiceContext(WithComponent(nil)).Load(context.Background()); err == nil {
		t.Fatal("expected nil component error")
	}
	if err := NewServiceContext(WithComponent(&dummyComponent{id: ""})).Load(context.Background()); err == nil {
		t.Fatal("expected empty id error")
	}

	sv := NewServiceContext(WithComponent(&dummyComponent{id: "a"}))
	if err := sv.Load(context.Background()); err != nil {
		t.Fatalf("first Load error: %v", err)
	}
	if err := sv.Load(context.Background()); !errors.Is(err, ErrAlreadyLoaded) {
		t.Fatalf("second Load = %v, want ErrAlreadyLoaded", err)
	}
}

type ctxCheckStopComp struct {
	id         string
	stopCtxErr error
}

func (c *ctxCheckStopComp) ID() string                                     { return c.id }
func (c *ctxCheckStopComp) InitFlags(*flag.FlagSet)                        {}
func (c *ctxCheckStopComp) Activate(context.Context, ServiceContext) error { return nil }
func (c *ctxCheckStopComp) Stop(ctx context.Context) error {
	c.stopCtxErr = ctx.Err()
	return nil
}

func TestLoadRollbackUsesUncanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	a := &ctxCheckStopComp{id: "a"}
	b := &dummyComponent{id: "b", activateErr: errors.New("canceled")}
	cancel()

	sv := NewServiceContext(WithComponent(a), WithComponent(b))
	if err := sv.Load(ctx); err == nil {
		t.Fatal("expected activate error")
	}
	if a.stopCtxErr != nil {
		t.Fatalf("rollback Stop received canceled ctx: %v", a.stopCtxErr)
	}
}

func TestEnvFileDoesNotMutateProcessEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, "test.env")
	if err := os.WriteFile(envPath, []byte("APP_A_VALUE=from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	comp := &dummyComponent{id: "a"}
	sv := NewServiceContext(
		WithComponent(comp),
		WithEnvPrefix("APP_"),
		WithEnvFile(envPath),
	)
	if err := sv.Load(context.Background()); err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if comp.value != "from-file" {
		t.Fatalf("got %q, want from-file", comp.value)
	}
	if _, ok := os.LookupEnv("APP_A_VALUE"); ok {
		t.Fatal("dotenv mutated process environment")
	}
}
