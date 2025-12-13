package eventbus

import (
	"context"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"

	"go.uber.org/zap"
)

// BusPublisher bridges domain EventPublisherPort to the EventBus.
type BusPublisher struct {
	bus *EventBus
}

// NewBusPublisher constructs a new BusPublisher implementing ports.EventPublisherPort.
func NewBusPublisher(bus *EventBus, logger *zap.Logger) ports.EventPublisherPort {
	return &BusPublisher{bus: bus}
}

func (p *BusPublisher) Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error {
	// fire-and-forget semantics from domain perspective; bus.Publish is non-blocking
	return p.bus.Publish(ctx, evt)
}
