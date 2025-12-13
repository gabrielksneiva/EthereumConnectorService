package ports

import (
	"context"
	"errors"
)

var ErrUnsupported = errors.New("unsupported operation")

// BlockchainTxSenderPort abstracts raw tx submission to the blockchain node.
type BlockchainTxSenderPort interface {
	// SendRawTransaction sends a fully-signed transaction bytes to the node.
	// Returns the transaction hash (hex, with 0x) or an error.
	SendRawTransaction(ctx context.Context, signedTx []byte) (txHash string, err error)

	// Optional: convenience when you already have hex-encoded signed tx.
	SendRawTransactionHex(ctx context.Context, signedTxHex string) (txHash string, err error)
}
