package service

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"

	"go.uber.org/zap"
)

var (
	ErrTxNotFound      = errors.New("transaction not found")
	ErrInvalidTxState  = errors.New("invalid transaction state")
	ErrReceiptNotFound = errors.New("receipt not found")
)

type TransactionService struct {
	repo      ports.TxRepositoryPort
	signer    ports.WalletSignerPort
	sender    ports.BlockchainTxSenderPort
	query     ports.BlockchainQueryPort
	publisher ports.EventPublisherPort
	logger    *zap.Logger
}

// NewTransactionService creates the service with required ports injected.
func NewTransactionService(
	repo ports.TxRepositoryPort,
	signer ports.WalletSignerPort,
	sender ports.BlockchainTxSenderPort,
	query ports.BlockchainQueryPort,
	publisher ports.EventPublisherPort,
	Logger *zap.Logger,
) *TransactionService {
	return &TransactionService{
		repo:      repo,
		signer:    signer,
		sender:    sender,
		query:     query,
		publisher: publisher,
		logger:    Logger,
	}
}

// CreateTransaction persists a new pending transaction and publishes TxCreated.
func (s *TransactionService) CreateTransaction(ctx context.Context, tx *entity.Transaction) error {
	if tx == nil {
		return errors.New("nil transaction")
	}
	tx.Status = entity.TxStatusPending
	if err := s.repo.Save(ctx, tx); err != nil {
		return err
	}
	if s.logger != nil {
		s.logger.Sugar().Infow("tx.create", "tx_id", tx.ID)
	}
	evt := entity.TxCreatedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID}
	_ = s.publisher.Publish(ctx, evt, s.logger)
	return nil
}

// SignAndSend signs the transaction, saves intermediate state, sends to node and publishes events.
// Returns chain tx hash on success.
func (s *TransactionService) SignAndSend(ctx context.Context, txID string, chain string) (string, error) {
	tx, err := s.repo.FindByID(ctx, txID)
	if err != nil {
		return "", ErrTxNotFound
	}

	if tx.Status != entity.TxStatusPending && tx.Status != entity.TxStatusSigned {
		return "", ErrInvalidTxState
	}

	// Sign
	if s.logger != nil {
		s.logger.Sugar().Infow("tx.sign.start", "tx_id", tx.ID)
	}
	// If no fee info provided by client, attempt to estimate EIP-1559 fees from the chain.
	if tx.GasPrice == nil && tx.MaxPriorityFeePerGas == nil && tx.MaxFeePerGas == nil {
		if s.query != nil {
			if tip, maxFee, err := s.query.EstimateFees(ctx, chain); err == nil {
				tx.MaxPriorityFeePerGas = tip
				tx.MaxFeePerGas = maxFee
			} else {
				if s.logger != nil {
					s.logger.Sugar().Warnw("fee.estimate.failed", "tx_id", tx.ID, "error", err)
				}
			}
		}
	}

	// Before signing, ensure the `from` address has enough balance to cover value+gas*price.
	if tx.From != "" && s.query != nil {
		// determine price per gas to use for cost estimate
		var pricePerGas *big.Int
		if tx.MaxFeePerGas != nil {
			pricePerGas = tx.MaxFeePerGas
		} else if tx.GasPrice != nil {
			pricePerGas = tx.GasPrice
		} else {
			// fallback to estimate fees
			if tip, maxFee, err := s.query.EstimateFees(ctx, chain); err == nil {
				if maxFee != nil {
					pricePerGas = maxFee
				} else {
					pricePerGas = tip
				}
			} else {
				pricePerGas = big.NewInt(1)
			}
		}
		// compute cost = value + gas * pricePerGas
		cost := new(big.Int)
		val := tx.Value
		if val == nil {
			val = big.NewInt(0)
		}
		gasMul := new(big.Int).Mul(new(big.Int).SetUint64(tx.Gas), pricePerGas)
		cost.Add(cost, val)
		cost.Add(cost, gasMul)

		if bal, err := s.query.GetBalance(ctx, tx.From); err == nil {
			if bal.Cmp(cost) < 0 {
				// mark transaction as failed and publish event
				reason := fmt.Sprintf("insufficient balance: have %s need %s", bal.String(), cost.String())
				if s.logger != nil {
					s.logger.Sugar().Errorw("insufficient balance", "have", bal.String(), "need", cost.String(), "tx_id", tx.ID)
				}
				_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusFailed, map[string]interface{}{"error_message": reason})
				_ = s.publisher.Publish(ctx, entity.TxFailedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, Error: reason}, s.logger)
				return "", errors.New(reason)
			}
		} else {
			if s.logger != nil {
				s.logger.Sugar().Infow("balance.check.failed", "error", err, "tx_id", tx.ID)
			}
		}
	}

	// Attempt sign + send with retries for nonce collisions
	var lastErr error
	maxAttempts := 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		// refresh nonce for attempts > 0
		if attempt > 0 && tx.From != "" && s.query != nil {
			if n, err := s.query.GetNonce(ctx, tx.From); err == nil {
				tx.Nonce = n
			}
		}

		signedBytes, err := s.signer.SignTransaction(ctx, tx)
		if err != nil {
			if s.logger != nil {
				s.logger.Sugar().Errorw("tx.sign.failed", "tx_id", tx.ID, "error", err)
			}
			_ = s.publisher.Publish(ctx, entity.TxFailedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, Error: err.Error()}, s.logger)
			return "", err
		}
		rawHex := "0x" + hex.EncodeToString(signedBytes)
		_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusSigned, map[string]interface{}{"raw_tx_hex": rawHex})
		_ = s.publisher.Publish(ctx, entity.TxSignedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, TxHash: ""}, s.logger)

		txHash, err := s.sender.SendRawTransaction(ctx, chain, signedBytes)
		if err == nil {
			if s.logger != nil {
				s.logger.Sugar().Infow("tx.send.success", "tx_id", tx.ID, "tx_hash", txHash)
			}
			_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusSent, map[string]interface{}{"tx_hash": txHash})
			_ = s.publisher.Publish(ctx, entity.TxSentEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, TxHash: txHash}, s.logger)
			return txHash, nil
		}

		lastErr = err
		// log and determine if retryable (nonce-related)
		errStr := err.Error()
		if s.logger != nil {
			s.logger.Sugar().Errorw("tx.send.failed", "tx_id", tx.ID, "error", err)
		}
		if strings.Contains(errStr, "nonce") || strings.Contains(errStr, "replacement transaction") || strings.Contains(errStr, "already known") {
			// retry: update nonce and try again
			if s.query != nil && tx.From != "" {
				if n, err := s.query.GetNonce(ctx, tx.From); err == nil {
					tx.Nonce = n
					continue
				}
			}
			continue
		}
		break
	}

	// all attempts failed
	if lastErr != nil {
		_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusFailed, map[string]interface{}{"error_message": lastErr.Error()})
		_ = s.publisher.Publish(ctx, entity.TxFailedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, Error: lastErr.Error()}, s.logger)
		return "", lastErr
	}
	return "", errors.New("unknown send failure")
}

// MonitorConfirmation polls for receipt once and returns it (suitable for worker retry loops).
// If not found returns ErrReceiptNotFound (caller should retry/backoff).
func (s *TransactionService) MonitorConfirmation(ctx context.Context, txHash string) (*entity.Receipt, error) {
	if s.logger != nil {
		s.logger.Sugar().Infow("tx.monitor.one", "tx_hash", txHash)
	}
	receipt, err := s.query.GetTransactionReceipt(ctx, txHash)
	if err != nil {
		return nil, err
	}
	if receipt == nil {
		return nil, ErrReceiptNotFound
	}

	// Find corresponding tx and update
	tx, _ := s.repo.FindByHash(ctx, txHash)
	if tx != nil {
		_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusConfirmed, map[string]interface{}{
			"confirmed_at": time.Now().UTC(),
		})
		if s.logger != nil {
			s.logger.Sugar().Infow("tx.confirmed", "tx_id", tx.ID, "tx_hash", txHash, "block_number", receipt.BlockNumber)
		}
		_ = s.publisher.Publish(ctx, entity.TxConfirmedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, TxHash: txHash, Receipt: *receipt}, s.logger)
	}

	return receipt, nil
}

func (s *TransactionService) GetByID(ctx context.Context, id string) (*entity.Transaction, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *TransactionService) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return s.repo.ListPending(ctx, limit)
}

// SignerAddress returns the address of the configured wallet signer, or an error
// if no signer is available.
func (s *TransactionService) SignerAddress(ctx context.Context) (string, error) {
	if s.signer == nil {
		return "", errors.New("no wallet signer configured")
	}
	return s.signer.Address(ctx)
}

// NextNonce returns the pending nonce for the given address by delegating to the
// configured BlockchainQueryPort. Returns an error if the query port is not available
// or the call fails.
func (s *TransactionService) NextNonce(ctx context.Context, address string) (uint64, error) {
	if s.query == nil {
		return 0, errors.New("blockchain query port not configured")
	}
	return s.query.GetNonce(ctx, address)
}

// Balance delegates to the BlockchainQueryPort to return the native balance for an address.
func (s *TransactionService) Balance(ctx context.Context, address string) (*big.Int, error) {
	if s.query == nil {
		return nil, errors.New("blockchain query port not configured")
	}
	return s.query.GetBalance(ctx, address)
}
