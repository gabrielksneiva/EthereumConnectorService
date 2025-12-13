package service

import (
	"context"
	"encoding/hex"
	"errors"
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
func (s *TransactionService) SignAndSend(ctx context.Context, txID string) (string, error) {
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

	// Send
	txHash, err := s.sender.SendRawTransaction(ctx, signedBytes)
	if err != nil {
		if s.logger != nil {
			s.logger.Sugar().Errorw("tx.send.failed", "tx_id", tx.ID, "error", err)
		}
		_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusFailed, map[string]interface{}{"error_message": err.Error()})
		_ = s.publisher.Publish(ctx, entity.TxFailedEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, Error: err.Error()}, s.logger)
		return "", err
	}
	if s.logger != nil {
		s.logger.Sugar().Infow("tx.send.success", "tx_id", tx.ID, "tx_hash", txHash)
	}

	_ = s.repo.UpdateStatus(ctx, tx.ID, entity.TxStatusSent, map[string]interface{}{"tx_hash": txHash})
	_ = s.publisher.Publish(ctx, entity.TxSentEvent{BaseEvent: entity.BaseEvent{When: time.Now().UTC()}, TxID: tx.ID, TxHash: txHash}, s.logger)

	return txHash, nil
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
