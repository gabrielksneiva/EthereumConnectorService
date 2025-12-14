package eventbus

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"EthereumConnectorService/internal/domain/entity"
	"fmt"
)

func TestWorkerProcessesEvents(t *testing.T) {
	t.Parallel()
	b := NewEventBus(nil)
	var seen int32
	h := func(ctx context.Context, evt entity.Event) error {
		atomic.AddInt32(&seen, 1)
		return nil
	}
	cfg := WorkerConfig{Topic: "TxCreated", BufferSize: 4, Parallelism: 2, MaxRetries: 1, RetryBackoff: time.Millisecond}
	w := NewWorker(b, cfg, h)
	if err := w.Start(context.Background()); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	// publish events
	for i := 0; i < 3; i++ {
		_ = b.Publish(context.Background(), entity.TxCreatedEvent{})
	}

	time.Sleep(50 * time.Millisecond)
	w.Stop()
	if atomic.LoadInt32(&seen) == 0 {
		t.Fatalf("expected handler to be invoked")
	}
}

func TestWorker_StartStop_Noop(t *testing.T) {
	b := NewEventBus(nil)
	cfg := WorkerConfig{Topic: "t", BufferSize: 1, Parallelism: 1, MaxRetries: 1, RetryBackoff: time.Millisecond}
	handler := func(ctx context.Context, evt entity.Event) error { return nil }
	w := NewWorker(b, cfg, handler)
	// start with a context and stop quickly
	ctx, cancel := context.WithCancel(context.Background())
	if err := w.Start(ctx); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	cancel()
	w.Stop()
}

func TestWorker_HandlerRetries(t *testing.T) {
	t.Parallel()
	b := NewEventBus(nil)
	var attempts int32
	handler := func(ctx context.Context, evt entity.Event) error {
		attempts++
		if attempts < 2 {
			return fmt.Errorf("fail attempt %d", attempts)
		}
		return nil
	}
	cfg := WorkerConfig{Topic: "TxCreated", BufferSize: 2, Parallelism: 1, MaxRetries: 3, RetryBackoff: 10 * time.Millisecond}
	w := NewWorker(b, cfg, handler)
	if err := w.Start(context.Background()); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	// publish one event
	_ = b.Publish(context.Background(), entity.TxCreatedEvent{})
	// wait for handler retries to occur
	time.Sleep(100 * time.Millisecond)
	w.Stop()
	if attempts < 2 {
		t.Fatalf("expected handler to retry at least once, got %d", attempts)
	}
}

func TestNewWorker_Defaults(t *testing.T) {
	t.Parallel()
	b := NewEventBus(nil)
	// zero-values should be replaced with defaults
	cfg := WorkerConfig{Topic: "t"}
	handler := func(ctx context.Context, evt entity.Event) error { return nil }
	w := NewWorker(b, cfg, handler)
	if w.cfg.Parallelism != 1 {
		t.Fatalf("expected default Parallelism=1, got %d", w.cfg.Parallelism)
	}
	if w.cfg.MaxRetries != 3 {
		t.Fatalf("expected default MaxRetries=3, got %d", w.cfg.MaxRetries)
	}
	if w.cfg.RetryBackoff <= 0 {
		t.Fatalf("expected positive RetryBackoff, got %v", w.cfg.RetryBackoff)
	}
}

func TestWorker_Start_SubscribeError(t *testing.T) {
	b := NewEventBus(nil)
	// close bus so SubscribeBuffered will error
	_ = b.Shutdown(context.Background())

	cfg := WorkerConfig{Topic: "t", BufferSize: 1}
	// provide a function matching EventHandler signature
	handler := func(ctx context.Context, evt entity.Event) error { return nil }
	w := NewWorker(b, cfg, handler)
	if err := w.Start(context.Background()); err == nil {
		t.Fatalf("expected Start to return error when bus subscription fails")
	}
}
