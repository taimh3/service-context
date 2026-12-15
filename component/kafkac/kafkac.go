// Package kafkac provides a Kafka (sarama) sync producer and consumer-group
// factory that share one configuration and propagate trace context.
package kafkac

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	sctx "github.com/taimaifika/service-context/v2"
)

const tracerName = "github.com/taimaifika/service-context/v2/component/kafkac"

type config struct {
	brokers     string
	clientID    string
	version     string
	maxRetries  int
	timeout     time.Duration
	saslUser    string
	saslPass    string
	tls         bool
	tlsInsecure bool
}

// Component owns a sarama.SyncProducer and creates consumer groups with the
// same broker/auth/TLS settings. Flags for ID "kafka": -kafka-brokers,
// -kafka-sasl-user, -kafka-sasl-pass, -kafka-tls, ...
type Component struct {
	id string
	config
	producer sarama.SyncProducer
	injected bool
}

type Option func(*Component)

func WithBrokers(brokers ...string) Option {
	return func(c *Component) { c.brokers = strings.Join(brokers, ",") }
}

func WithSASL(user, pass string) Option {
	return func(c *Component) { c.saslUser, c.saslPass = user, pass }
}

// WithProducer uses p instead of connecting to the brokers (e.g. a
// sarama/mocks producer in tests). The component still closes it on Stop.
func WithProducer(p sarama.SyncProducer) Option {
	return func(c *Component) { c.producer, c.injected = p, true }
}

func New(id string, opts ...Option) *Component {
	c := &Component{
		id: id,
		config: config{
			brokers:    "localhost:9092",
			maxRetries: 3,
			timeout:    10 * time.Second,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *Component) ID() string { return c.id }

func (c *Component) InitFlags(fs *flag.FlagSet) {
	p := c.id + "-"
	fs.StringVar(&c.brokers, p+"brokers", c.brokers, "Comma-separated Kafka broker addresses")
	fs.StringVar(&c.clientID, p+"client-id", c.clientID, "Kafka client.id (empty = sarama default)")
	fs.StringVar(&c.version, p+"version", c.version, "Kafka protocol version, e.g. 3.6.0 (empty = sarama default)")
	fs.IntVar(&c.maxRetries, p+"max-retries", c.maxRetries, "Producer max retries")
	fs.DurationVar(&c.timeout, p+"timeout", c.timeout, "Producer timeout waiting for acks")
	fs.StringVar(&c.saslUser, p+"sasl-user", c.saslUser, "SASL/PLAIN user (empty disables SASL)")
	sctx.SecretVar(fs, &c.saslPass, p+"sasl-pass", c.saslPass, "SASL/PLAIN password")
	fs.BoolVar(&c.tls, p+"tls", c.tls, "Connect with TLS")
	fs.BoolVar(&c.tlsInsecure, p+"tls-insecure-skip-verify", c.tlsInsecure, "Skip TLS certificate verification (testing only)")
}

// Config returns a sarama config with the component's broker, auth, TLS and
// version settings. It is used for the producer and for consumer groups.
func (c *Component) Config() (*sarama.Config, error) {
	cfg := sarama.NewConfig()
	if c.clientID != "" {
		cfg.ClientID = c.clientID
	}
	if c.version != "" {
		v, err := sarama.ParseKafkaVersion(c.version)
		if err != nil {
			return nil, fmt.Errorf("kafkac %s: %w", c.id, err)
		}
		cfg.Version = v
	}
	if c.saslUser != "" {
		cfg.Net.SASL.Enable = true
		cfg.Net.SASL.Mechanism = sarama.SASLTypePlaintext
		cfg.Net.SASL.User = c.saslUser
		cfg.Net.SASL.Password = c.saslPass
	}
	if c.tls {
		cfg.Net.TLS.Enable = true
		cfg.Net.TLS.Config = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: c.tlsInsecure, //nolint:gosec // opt-in flag for testing
		}
	}

	cfg.Producer.Return.Successes = true
	cfg.Producer.Return.Errors = true
	cfg.Producer.RequiredAcks = sarama.WaitForAll
	cfg.Producer.Retry.Max = c.maxRetries
	cfg.Producer.Timeout = c.timeout

	cfg.Consumer.Return.Errors = true
	return cfg, nil
}

func (c *Component) addrs() []string {
	var out []string
	for _, a := range strings.Split(c.brokers, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

func (c *Component) Activate(_ context.Context, _ sctx.ServiceContext) error {
	if c.injected {
		return nil
	}
	cfg, err := c.Config()
	if err != nil {
		return err
	}
	slog.Info("Creating Kafka producer", slog.String("component", c.id), slog.Any("brokers", c.addrs()))
	producer, err := sarama.NewSyncProducer(c.addrs(), cfg)
	if err != nil {
		return fmt.Errorf("kafkac %s: create producer: %w", c.id, err)
	}
	c.producer = producer
	return nil
}

func (c *Component) Stop(_ context.Context) error {
	if c.producer == nil {
		return nil
	}
	err := c.producer.Close()
	c.producer = nil
	if err != nil {
		return fmt.Errorf("kafkac %s: close producer: %w", c.id, err)
	}
	return nil
}

// Producer returns the underlying sync producer (nil before Activate).
func (c *Component) Producer() sarama.SyncProducer { return c.producer }

// SendMessage publishes value under key to topic.
func (c *Component) SendMessage(ctx context.Context, topic string, key, value []byte) error {
	_, _, err := c.Send(ctx, &sarama.ProducerMessage{
		Topic: topic,
		Key:   sarama.ByteEncoder(key),
		Value: sarama.ByteEncoder(value),
	})
	return err
}

// Send publishes msg, injecting the trace context of ctx into its headers.
func (c *Component) Send(ctx context.Context, msg *sarama.ProducerMessage) (partition int32, offset int64, err error) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, msg.Topic+" publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", msg.Topic),
			attribute.String("messaging.operation.type", "publish"),
		))
	defer span.End()

	if c.producer == nil {
		err = sarama.ErrNotConnected
	} else {
		otel.GetTextMapPropagator().Inject(ctx, (*producerCarrier)(msg))
		partition, offset, err = c.producer.SendMessage(msg)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return 0, 0, fmt.Errorf("kafkac %s: send to %s: %w", c.id, msg.Topic, err)
	}

	span.SetAttributes(
		attribute.Int("messaging.destination.partition.id", int(partition)),
		attribute.Int64("messaging.kafka.offset", offset),
	)
	slog.DebugContext(ctx, "Kafka message sent",
		slog.String("component", c.id), slog.String("topic", msg.Topic),
		slog.Int("partition", int(partition)), slog.Int64("offset", offset))
	return partition, offset, nil
}

// NewConsumerGroup creates a consumer group with the component settings
// (brokers, SASL, TLS, version). The caller owns and must close it.
func (c *Component) NewConsumerGroup(groupID string) (sarama.ConsumerGroup, error) {
	cfg, err := c.Config()
	if err != nil {
		return nil, err
	}
	group, err := sarama.NewConsumerGroup(c.addrs(), groupID, cfg)
	if err != nil {
		return nil, fmt.Errorf("kafkac %s: create consumer group %s: %w", c.id, groupID, err)
	}
	return group, nil
}

// ContextFromMessage returns ctx carrying the trace context found in the
// message headers, so consumer spans continue the producer trace.
func ContextFromMessage(ctx context.Context, msg *sarama.ConsumerMessage) context.Context {
	return otel.GetTextMapPropagator().Extract(ctx, consumerCarrier(msg.Headers))
}

// producerCarrier adapts ProducerMessage headers to propagation.TextMapCarrier.
type producerCarrier sarama.ProducerMessage

func (p *producerCarrier) Get(key string) string {
	for _, h := range p.Headers {
		if string(h.Key) == key {
			return string(h.Value)
		}
	}
	return ""
}

func (p *producerCarrier) Set(key, value string) {
	for i, h := range p.Headers {
		if string(h.Key) == key {
			p.Headers[i].Value = []byte(value)
			return
		}
	}
	p.Headers = append(p.Headers, sarama.RecordHeader{Key: []byte(key), Value: []byte(value)})
}

func (p *producerCarrier) Keys() []string {
	keys := make([]string, len(p.Headers))
	for i, h := range p.Headers {
		keys[i] = string(h.Key)
	}
	return keys
}

// consumerCarrier adapts ConsumerMessage headers (read-only).
type consumerCarrier []*sarama.RecordHeader

func (c consumerCarrier) Get(key string) string {
	for _, h := range c {
		if h != nil && string(h.Key) == key {
			return string(h.Value)
		}
	}
	return ""
}

func (c consumerCarrier) Set(string, string) {}

func (c consumerCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for _, h := range c {
		if h != nil {
			keys = append(keys, string(h.Key))
		}
	}
	return keys
}
