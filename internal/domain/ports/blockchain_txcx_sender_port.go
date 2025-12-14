package ports

import (
	"context"
	"errors"
)

var ErrUnsupported = errors.New("unsupported operation")

// BlockchainTxSenderPort abstracts raw tx submission to the blockchain node.
// The first parameter after ctx is the logical chain identifier (may be empty to select default).
type BlockchainTxSenderPort interface {
	// SendRawTransaction sends a fully-signed transaction bytes to the node for the given chain.
	// Returns the transaction hash (hex, with 0x) or an error.
	SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (txHash string, err error)

	// Optional: convenience when you already have hex-encoded signed tx.
	SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (txHash string, err error)
}
