// Package events implements the asynchronous event bus on top of NATS JetStream.
//
// Durable domain events (binstore.*) are persisted in a JetStream stream and
// consumed by durable consumers, so every service receives each event exactly
// once per consumer group even if it was offline. Realtime fan-out messages
// (rt.*) use core NATS and are delivered to every subscriber instance.
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const streamName = "BINSTORE"

// Event is the envelope used for every domain event.
type Event struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Time    time.Time       `json:"time"`
	Source  string          `json:"source"`
	Data    json.RawMessage `json:"data"`
}

// Decode unmarshals the event payload.
func (e Event) Decode(v any) error { return json.Unmarshal(e.Data, v) }

// Handler processes one event. Returning an error causes redelivery.
type Handler func(ctx context.Context, e Event) error

// Bus is a connection to the event backbone.
type Bus struct {
	nc      *nats.Conn
	js      jetstream.JetStream
	service string
	ccs     []jetstream.ConsumeContext
}

// Connect dials NATS (retrying) and ensures the event stream exists.
func Connect(ctx context.Context, url, service string) (*Bus, error) {
	var nc *nats.Conn
	var err error
	for attempt := 1; attempt <= 30; attempt++ {
		nc, err = nats.Connect(url, nats.Name(service), nats.MaxReconnects(-1), nats.ReconnectWait(2*time.Second))
		if err == nil {
			break
		}
		slog.Warn("nats not ready, retrying", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		return nil, err
	}
	_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:      streamName,
		Subjects:  []string{"binstore.>"},
		Retention: jetstream.LimitsPolicy,
		MaxAge:    7 * 24 * time.Hour,
		Storage:   jetstream.FileStorage,
		Duplicates: 2 * time.Minute,
	})
	if err != nil {
		return nil, fmt.Errorf("ensure stream: %w", err)
	}
	return &Bus{nc: nc, js: js, service: service}, nil
}

// Publish persists a domain event on subject.
func (b *Bus) Publish(ctx context.Context, subject string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	ev := Event{ID: uuid.NewString(), Type: subject, Time: time.Now().UTC(), Source: b.service, Data: raw}
	body, _ := json.Marshal(ev)
	_, err = b.js.Publish(ctx, subject, body, jetstream.WithMsgID(ev.ID))
	if err != nil {
		slog.Error("publish event failed", "subject", subject, "err", err)
	}
	return err
}

// PublishRT sends a realtime (non-persisted) message to every subscriber.
func (b *Bus) PublishRT(subject string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return b.nc.Publish(subject, raw)
}

// Subscribe attaches a durable consumer that receives events on subjects.
func (b *Bus) Subscribe(ctx context.Context, durable string, subjects []string, h Handler) error {
	cons, err := b.js.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:        durable,
		FilterSubjects: subjects,
		AckPolicy:      jetstream.AckExplicitPolicy,
		DeliverPolicy:  jetstream.DeliverAllPolicy,
		AckWait:        30 * time.Second,
		MaxDeliver:     8,
	})
	if err != nil {
		return fmt.Errorf("create consumer %s: %w", durable, err)
	}
	cc, err := cons.Consume(func(msg jetstream.Msg) {
		var ev Event
		if err := json.Unmarshal(msg.Data(), &ev); err != nil {
			slog.Error("drop malformed event", "subject", msg.Subject(), "err", err)
			_ = msg.Term()
			return
		}
		hctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := h(hctx, ev); err != nil {
			slog.Error("event handler failed", "subject", ev.Type, "id", ev.ID, "err", err)
			_ = msg.NakWithDelay(3 * time.Second)
			return
		}
		_ = msg.Ack()
	})
	if err != nil {
		return err
	}
	b.ccs = append(b.ccs, cc)
	return nil
}

// SubscribeRT subscribes to realtime messages (every instance receives them).
func (b *Bus) SubscribeRT(subject string, h func(subject string, data []byte)) (*nats.Subscription, error) {
	return b.nc.Subscribe(subject, func(m *nats.Msg) { h(m.Subject, m.Data) })
}

// Notify asks the notification service to deliver a notification.
func (b *Bus) Notify(ctx context.Context, n Notification) {
	if len(n.UserIDs) == 0 {
		return
	}
	_ = b.Publish(ctx, SubjectNotify, n)
}

// Close drains the connection.
func (b *Bus) Close() {
	for _, cc := range b.ccs {
		cc.Stop()
	}
	_ = b.nc.Drain()
}
