package kafkac

import (
	"context"
	"errors"
	"flag"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/IBM/sarama/mocks"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestDefaultsAndLifecycle(t *testing.T) {
	c := New("kafka")
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))

	if c.brokers != "localhost:9092" || c.maxRetries != 3 || c.timeout != 10*time.Second {
		t.Fatalf("unexpected defaults: %+v", c.config)
	}
	if c.Producer() != nil {
		t.Fatal("expected nil producer before activate")
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestConfigSharedByProducerAndConsumer(t *testing.T) {
	c := New("kafka", WithSASL("user", "pass"))
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	c.InitFlags(fs)
	if err := fs.Parse([]string{"-kafka-tls", "-kafka-version=3.6.0"}); err != nil {
		t.Fatal(err)
	}

	cfg, err := c.Config()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Net.SASL.Enable || cfg.Net.SASL.User != "user" || cfg.Net.SASL.Password != "pass" {
		t.Fatal("SASL settings missing from shared config")
	}
	if !cfg.Net.TLS.Enable || cfg.Version != sarama.V3_6_0_0 {
		t.Fatal("TLS/version settings missing from shared config")
	}
	if !cfg.Consumer.Return.Errors || !cfg.Producer.Return.Successes {
		t.Fatal("producer/consumer settings missing")
	}

	c.version = "not-a-version"
	if _, err := c.Config(); err == nil {
		t.Fatal("expected invalid version error")
	}
}

func TestSendInjectsTraceContext(t *testing.T) {
	prevProp := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	tp := sdktrace.NewTracerProvider()
	prevTP := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTextMapPropagator(prevProp)
		otel.SetTracerProvider(prevTP)
	})

	mp := mocks.NewSyncProducer(t, nil)
	var sent *sarama.ProducerMessage
	mp.ExpectSendMessageWithMessageCheckerFunctionAndSucceed(func(m *sarama.ProducerMessage) error {
		sent = m
		return nil
	})

	c := New("kafka", WithProducer(mp))
	if err := c.Activate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}

	ctx, parent := tp.Tracer("test").Start(context.Background(), "parent")
	if err := c.SendMessage(ctx, "topic", []byte("k"), []byte("v")); err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	parent.End()

	if sent == nil || (*producerCarrier)(sent).Get("traceparent") == "" {
		t.Fatal("expected traceparent header on the produced message")
	}

	// The consumer side continues the same trace.
	headers := make([]*sarama.RecordHeader, len(sent.Headers))
	for i := range sent.Headers {
		headers[i] = &sent.Headers[i]
	}
	got := trace.SpanContextFromContext(ContextFromMessage(context.Background(), &sarama.ConsumerMessage{Headers: headers}))
	if got.TraceID() != parent.SpanContext().TraceID() {
		t.Fatalf("trace id not propagated: got %s want %s", got.TraceID(), parent.SpanContext().TraceID())
	}

	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestSendError(t *testing.T) {
	mp := mocks.NewSyncProducer(t, nil)
	mp.ExpectSendMessageAndFail(sarama.ErrOutOfBrokers)
	c := New("kafka", WithProducer(mp))
	if err := c.SendMessage(context.Background(), "topic", nil, []byte("v")); !errors.Is(err, sarama.ErrOutOfBrokers) {
		t.Fatalf("expected ErrOutOfBrokers, got %v", err)
	}
	_ = c.Stop(context.Background())

	if err := New("kafka").SendMessage(context.Background(), "topic", nil, nil); !errors.Is(err, sarama.ErrNotConnected) {
		t.Fatalf("expected ErrNotConnected before Activate, got %v", err)
	}
}
