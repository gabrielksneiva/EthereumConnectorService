package ethereum_rpc

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sync"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"

	"go.uber.org/zap"
)

// ChainRouter routes blockchain requests to per-chain EthRPC clients.
// It implements both BlockchainTxSenderPort and BlockchainQueryPort.
type ChainRouter struct {
	clients map[string]*EthRPC
	// default key when chain is empty
	defaultKey string
	mu         sync.RWMutex
	logger     *zap.Logger
}

// NewChainRouter constructs router from mapping chain->rpcURL.
func NewChainRouter(mapping map[string]string, logger *zap.Logger) (*ChainRouter, error) {
	if len(mapping) == 0 {
		return nil, errors.New("no chain endpoints configured")
	}
	cr := &ChainRouter{clients: map[string]*EthRPC{}, logger: logger}
	for k, url := range mapping {
		cr.clients[k] = New(url, logger)
		if cr.defaultKey == "" {
			cr.defaultKey = k
		}
	}
	return cr, nil
}

func (c *ChainRouter) pick(chain string) (*EthRPC, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if chain == "" {
		chain = c.defaultKey
	}
	if client, ok := c.clients[chain]; ok {
		return client, nil
	}
	return nil, fmt.Errorf("unknown chain: %s", chain)
}

// --- sender port ---
func (c *ChainRouter) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	cli, err := c.pick(chain)
	if err != nil {
		// fallback to unsupported
		return "", ports.ErrUnsupported
	}
	return cli.SendRawTransaction(ctx, chain, signedTx)
}

func (c *ChainRouter) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
	cli, err := c.pick(chain)
	if err != nil {
		return "", ports.ErrUnsupported
	}
	return cli.SendRawTransactionHex(ctx, chain, signedTxHex)
}

// --- query port (uses default chain) ---
func (c *ChainRouter) GetBalance(ctx context.Context, address string) (*big.Int, error) { // placeholder to satisfy interface
	cli, err := c.pick("")
	if err != nil {
		return nil, ports.ErrUnsupported
	}
	return cli.GetBalance(ctx, address)
}

func (c *ChainRouter) GetNonce(ctx context.Context, address string) (uint64, error) {
	cli, err := c.pick("")
	if err != nil {
		return 0, ports.ErrUnsupported
	}
	return cli.GetNonce(ctx, address)
}

func (c *ChainRouter) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	cli, err := c.pick("")
	if err != nil {
		return nil, ports.ErrUnsupported
	}
	return cli.GetTransactionReceipt(ctx, txHash)
}

func (c *ChainRouter) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	cli, err := c.pick("")
	if err != nil {
		return nil, ports.ErrUnsupported
	}
	return cli.GetLogs(ctx, f)
}

func (c *ChainRouter) GetBlockNumber(ctx context.Context) (uint64, error) {
	cli, err := c.pick("")
	if err != nil {
		return 0, ports.ErrUnsupported
	}
	return cli.GetBlockNumber(ctx)
}

// EstimateFees routes fee estimation to the selected chain client.
func (c *ChainRouter) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	cli, err := c.pick(chain)
	if err != nil {
		return nil, nil, ports.ErrUnsupported
	}
	return cli.EstimateFees(ctx, chain)
}
