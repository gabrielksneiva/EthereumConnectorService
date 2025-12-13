package ports

import (
	"EthereumConnectorService/internal/domain/entity"
	"context"

	"go.uber.org/zap"
)

// EventPublisherPort allows domain services to publish domain events.
// Subscription and dispatching details belong to adapters.
type EventPublisherPort interface {
	// Publish a domain event. Implementations may be sync or async.
	Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error
}
