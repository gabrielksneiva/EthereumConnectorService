package eventbus

import (
	"context"
	"log"
	"time"

	"EthereumConnectorService/internal/domain/entity"
)

// EventHandler processes a single Event. Return error to trigger retry logic.
type EventHandler func(ctx context.Context, evt entity.Event) error

type WorkerConfig struct {
	Topic        string
	BufferSize   int
	MaxRetries   int
	RetryBackoff time.Duration
	Parallelism  int
}

type Worker struct {
	cfg     WorkerConfig
	bus     *EventBus
	handler EventHandler
	cancel  context.CancelFunc
	stopped chan struct{}
}

func NewWorker(bus *EventBus, cfg WorkerConfig, handler EventHandler) *Worker {
	if cfg.Parallelism <= 0 {
		cfg.Parallelism = 1
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 3
	}
	if cfg.RetryBackoff <= 0 {
		cfg.RetryBackoff = time.Second
	}
	return &Worker{cfg: cfg, bus: bus, handler: handler, stopped: make(chan struct{})}
}

func (w *Worker) Start(ctx context.Context) error {
	ch, unsubscribe, err := w.bus.SubscribeBuffered(w.cfg.Topic, w.cfg.BufferSize)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	w.cancel = cancel

	for i := 0; i < w.cfg.Parallelism; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case evt, ok := <-ch:
					if !ok {
						return
					}
					attempts := 0
					for {
						if err := w.handler(ctx, evt); err == nil {
							break
						} else {
							attempts++
							if attempts >= w.cfg.MaxRetries {
								log.Printf("worker: handler failed after %d attempts: %v", attempts, err)
								break
							}
							select {
							case <-time.After(w.cfg.RetryBackoff * time.Duration(attempts)):
							case <-ctx.Done():
								return
							}
						}
					}
				}
			}
		}()
	}

	go func() {
		<-ctx.Done()
		unsubscribe()
		close(w.stopped)
	}()

	return nil
}

func (w *Worker) Stop() {
	if w.cancel != nil {
		w.cancel()
		<-w.stopped
	}
}
