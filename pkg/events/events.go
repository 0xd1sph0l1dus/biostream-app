// Package events is the NATS JetStream backbone: one durable stream for the
// whole pipeline, helpers to publish (with optional dedup id and trace
// propagation) and to consume with explicit ack, retry backoff and a poison
// path for permanent failures.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/biostream/biostream/pkg/config"
	"github.com/biostream/biostream/pkg/domain"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

// ErrPermanent signals a poison message: the consumer terminates it instead of
// redelivering (a production system would route it to a DLQ stream).
var ErrPermanent = errors.New("permanent error")

// Handler processes one event. Returning nil acks; returning ErrPermanent
// terminates; any other error naks for retry with backoff.
type Handler func(ctx context.Context, subject string, data []byte) error

// Bus is a JetStream connection plus stream binding.
type Bus struct {
	nc     *nats.Conn
	js     jetstream.JetStream
	stream string
	// Logger is used to report nak/term decisions. Defaults to slog.Default();
	// services overwrite it with their structured logger.
	Logger *slog.Logger
}

// Connect dials NATS and initialises JetStream.
func Connect(cfg config.NATS) (*Bus, error) {
	nc, err := nats.Connect(cfg.URL,
		nats.Name("biostream"),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("nats connect: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("jetstream init: %w", err)
	}
	return &Bus{nc: nc, js: js, stream: cfg.Stream, Logger: slog.Default()}, nil
}

// EnsureStream creates or updates the pipeline stream.
func (b *Bus) EnsureStream(ctx context.Context) error {
	_, err := b.js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:      b.stream,
		Subjects:  []string{domain.StreamSubjects},
		Retention: jetstream.LimitsPolicy,
		Storage:   jetstream.FileStorage,
		MaxAge:    24 * time.Hour,
	})
	if err != nil {
		return fmt.Errorf("ensure stream: %w", err)
	}
	return nil
}

// Healthy reports NATS connectivity for readiness probes.
func (b *Bus) Healthy() bool { return b.nc.IsConnected() }

// Close drains and closes the connection.
func (b *Bus) Close() { _ = b.nc.Drain() }

// Publish marshals payload to JSON and publishes it. msgID, when non-empty,
// enables JetStream deduplication so safe retries do not duplicate events. The
// current trace context is injected into message headers for end-to-end traces.
func (b *Bus) Publish(ctx context.Context, subject, msgID string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", subject, err)
	}
	msg := &nats.Msg{Subject: subject, Data: data, Header: nats.Header{}}
	otel.GetTextMapPropagator().Inject(ctx, natsHeaderCarrier(msg.Header))

	var opts []jetstream.PublishOpt
	if msgID != "" {
		// Namespace the dedup id by subject so the same business key (e.g. a
		// sample id) reused across different event types never collides in the
		// JetStream dedup window.
		opts = append(opts, jetstream.WithMsgID(subject+":"+msgID))
	}
	if _, err := b.js.PublishMsg(ctx, msg, opts...); err != nil {
		return fmt.Errorf("publish %s: %w", subject, err)
	}
	return nil
}

// Consume binds a durable consumer filtered to one subject and dispatches to h.
// The returned stop function ends consumption. Failed messages are retried with
// backoff up to MaxDeliver, except ErrPermanent which is terminated immediately.
func (b *Bus) Consume(ctx context.Context, durable, filterSubject string, h Handler) (func(), error) {
	cons, err := b.js.CreateOrUpdateConsumer(ctx, b.stream, jetstream.ConsumerConfig{
		Durable:       durable,
		FilterSubject: filterSubject,
		AckPolicy:     jetstream.AckExplicitPolicy,
		DeliverPolicy: jetstream.DeliverAllPolicy,
		MaxDeliver:    5,
		AckWait:       60 * time.Second,
		BackOff:       []time.Duration{1 * time.Second, 5 * time.Second, 15 * time.Second},
	})
	if err != nil {
		return nil, fmt.Errorf("create consumer %s: %w", durable, err)
	}

	cc, err := cons.Consume(func(msg jetstream.Msg) {
		mctx := otel.GetTextMapPropagator().Extract(ctx, natsHeaderCarrier(msg.Headers()))
		err := h(mctx, msg.Subject(), msg.Data())
		switch {
		case err == nil:
			_ = msg.Ack()
		case errors.Is(err, ErrPermanent):
			b.Logger.WarnContext(mctx, "event terminated (poison message)",
				"consumer", durable, "subject", msg.Subject(), "error", err)
			_ = msg.Term()
		default:
			b.Logger.WarnContext(mctx, "event nak (will retry)",
				"consumer", durable, "subject", msg.Subject(), "error", err)
			_ = msg.NakWithDelay(2 * time.Second)
		}
	})
	if err != nil {
		return nil, fmt.Errorf("consume %s: %w", durable, err)
	}
	return cc.Stop, nil
}

// natsHeaderCarrier adapts nats.Header to the OTel TextMapCarrier interface so
// trace context flows across asynchronous boundaries.
type natsHeaderCarrier nats.Header

func (c natsHeaderCarrier) Get(key string) string { return nats.Header(c).Get(key) }
func (c natsHeaderCarrier) Set(key, val string)   { nats.Header(c).Set(key, val) }
func (c natsHeaderCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	return keys
}

var _ propagation.TextMapCarrier = natsHeaderCarrier{}
