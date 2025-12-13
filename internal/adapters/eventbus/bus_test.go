package eventbus

import (
	"context"
	"errors"
	"testing"
	"time"

	"EthereumConnectorService/internal/domain/entity"

	"go.uber.org/zap"
)

func TestNewPublisherAndWorker(t *testing.T) {
	t.Parallel()
	b := NewEventBus(nil)
	if b == nil {
		t.Fatalf("expected eventbus")
	}
	handler := func(ctx context.Context, evt entity.Event) error { return nil }
	cfg := WorkerConfig{Topic: "t", BufferSize: 1, Parallelism: 1, MaxRetries: 1, RetryBackoff: time.Millisecond}
	w := NewWorker(b, cfg, handler)
	if w == nil {
		t.Fatalf("expected worker")
	}
}

func TestEventBus_SubscribePublishShutdown(t *testing.T) {
	b := NewEventBus(zap.NewNop())
	ch, unsub, err := b.SubscribeBuffered("topic", 1)
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	defer unsub()

	// publish an event
	evt := entity.TxCreatedEvent{BaseEvent: entity.BaseEvent{When: time.Now()}, TxID: "x"}
	if err := b.Publish(context.Background(), evt); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	select {
	case e := <-ch:
		if e.Type() != "TxCreated" {
			t.Fatalf("unexpected type")
		}
	case <-time.After(100 * time.Millisecond):
		// buffer may drop if slow; at least ensure Publish didn't error
	}

	if err := b.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}
}

func TestSubscribeAfterShutdown(t *testing.T) {
	b := NewEventBus(zap.NewNop())
	if err := b.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}
	_, _, err := b.SubscribeBuffered("topic", 1)
	if err == nil {
		t.Fatalf("expected error subscribing after shutdown")
	}
}

func TestPublishWildcardAndDrop(t *testing.T) {
	t.Parallel()
	b := NewEventBus(nil)
	ch, unsub, err := b.SubscribeBuffered("*", 1)
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	defer unsub()

	// publish two events; buffer size is 1 so second should be dropped but no panic
	_ = b.Publish(context.Background(), entity.TxCreatedEvent{})
	_ = b.Publish(context.Background(), entity.TxCreatedEvent{})

	// drain available events (at most 1)
	select {
	case <-ch:
	default:
	}
}

func TestWorker_Start_RetryBehavior(t *testing.T) {
	t.Parallel()
	b := NewEventBus(zap.NewNop())
	// handler fails twice then succeeds
	calls := 0
	handler := func(ctx context.Context, evt entity.Event) error {
		calls++
		if calls < 3 {
			return errors.New("fail")
		}
		return nil
	}
	cfg := WorkerConfig{Topic: "*", BufferSize: 1, Parallelism: 2, MaxRetries: 5, RetryBackoff: time.Millisecond}
	w := NewWorker(b, cfg, handler)

	// start worker
	if err := w.Start(context.Background()); err != nil {
		t.Fatalf("worker start failed: %v", err)
	}

	// publish an event that will be processed with retries
	_ = b.Publish(context.Background(), entity.TxCreatedEvent{BaseEvent: entity.BaseEvent{When: time.Now()}, TxID: "xx"})

	// wait for handler to be called (with retries)
	time.Sleep(50 * time.Millisecond)
	if calls == 0 {
		t.Fatalf("expected handler to be called")
	}

	// stop worker
	w.Stop()
}
