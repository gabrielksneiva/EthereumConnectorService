package eventbus

import (
	"context"
	"errors"
	"sync"

	"EthereumConnectorService/internal/domain/entity"

	"go.uber.org/zap"
)

// EventBus is a simple in-memory pub/sub bus.
// It is an infrastructure adapter; domain only sees EventPublisherPort.
type EventBus struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan entity.Event]struct{}
	closed      bool
}

// NewEventBus constructs an EventBus.
func NewEventBus(logger *zap.Logger) *EventBus {
	return &EventBus{
		subscribers: make(map[string]map[chan entity.Event]struct{}),
	}
}

// SubscribeBuffered subscribes to a topic and returns a channel and an unsubscribe func.
// bufferSize==0 creates an unbuffered channel; prefer a buffered channel for workers.
func (b *EventBus) SubscribeBuffered(topic string, bufferSize int) (chan entity.Event, func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, nil, errors.New("eventbus closed")
	}
	ch := make(chan entity.Event, bufferSize)
	set, ok := b.subscribers[topic]
	if !ok {
		set = make(map[chan entity.Event]struct{})
		b.subscribers[topic] = set
	}
	set[ch] = struct{}{}
	unsub := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if s, ok := b.subscribers[topic]; ok {
			delete(s, ch)
			close(ch)
			if len(s) == 0 {
				delete(b.subscribers, topic)
			}
		}
	}
	return ch, unsub, nil
}

// Publish publishes the event to subscribers of evt.Type() and wildcard "*".
// Publication is non-blocking: if a subscriber's buffer is full, the event is dropped for that subscriber.
func (b *EventBus) Publish(ctx context.Context, evt entity.Event) error {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return errors.New("eventbus closed")
	}
	topic := evt.Type()
	if subs, ok := b.subscribers[topic]; ok {
		for ch := range subs {
			select {
			case ch <- evt:
			default:
				// drop to avoid blocking
			}
		}
	}
	if subs, ok := b.subscribers["*"]; ok {
		for ch := range subs {
			select {
			case ch <- evt:
			default:
			}
		}
	}
	return nil
}

// Shutdown closes all subscriber channels and marks the bus closed.
func (b *EventBus) Shutdown(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	for topic, set := range b.subscribers {
		for ch := range set {
			close(ch)
			delete(set, ch)
		}
		delete(b.subscribers, topic)
	}
	return nil
}
