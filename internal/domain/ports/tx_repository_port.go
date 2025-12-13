package ports

import (
	"EthereumConnectorService/internal/domain/entity"
	"context"
)

// TxRepositoryPort defines persistence operations for domain transactions.
type TxRepositoryPort interface {
	// Save persists a new transaction entity (TxPending initial state).
	Save(ctx context.Context, tx *entity.Transaction) error

	// UpdateStatus updates state (Pending, Sent, Confirmed, Failed) and optional fields.
	UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error

	// FindByID retrieves a transaction by internal ID.
	FindByID(ctx context.Context, id string) (*entity.Transaction, error)

	// FindByHash retrieves a transaction by chain tx hash (if already sent).
	FindByHash(ctx context.Context, hash string) (*entity.Transaction, error)

	// ListPending returns a page of transactions in Pending state to be processed by workers.
	ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error)
}
