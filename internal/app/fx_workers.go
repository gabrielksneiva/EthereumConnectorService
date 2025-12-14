package app

import (
	"context"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"EthereumConnectorService/internal/adapters/eventbus"
	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/service"
)

// RegisterWorkers registers event-driven workers via fx.Lifecycle.
func RegisterWorkers(lc fx.Lifecycle, bus *eventbus.EventBus, txSvc *service.TransactionService, logger *zap.Logger) {
	sug := logger.Sugar()

	handler := func(ctx context.Context, e entity.Event) error {
		// Accept both value and pointer event representations
		var created entity.TxCreatedEvent
		switch v := e.(type) {
		case entity.TxCreatedEvent:
			created = v
		case *entity.TxCreatedEvent:
			created = *v
		default:
			return nil
		}

		sug.Infow("event.received", "type", created.Type(), "tx_id", created.TxID)

		sug.Infow("tx.sign_and_send.start", "tx_id", created.TxID)
		// Resolve chain from stored transaction and pass it to SignAndSend
		txObj, _ := txSvc.GetByID(ctx, created.TxID)
		chain := ""
		if txObj != nil {
			chain = txObj.Chain
		}
		txHash, err := txSvc.SignAndSend(ctx, created.TxID, chain)
		if err != nil {
			sug.Errorw("tx.sign_and_send.failed", "tx_id", created.TxID, "error", err)
			return err
		}
		sug.Infow("tx.sign_and_send.success", "tx_id", created.TxID, "tx_hash", txHash)

		// Monitor in background (separate context so it survives handler return).
		go func(txh string) {
			sug.Infow("tx.monitor.start", "tx_id", created.TxID, "tx_hash", txh)
			backoff := time.Second
			for i := 0; i < 10; i++ {
				// use a fresh context per attempt so cancellation is explicit
				receipt, err := txSvc.MonitorConfirmation(context.Background(), txh)
				if err == nil && receipt != nil {
					sug.Infow("tx.confirmed", "tx_id", created.TxID, "tx_hash", txh, "block_number", receipt.BlockNumber)
					return
				}
				sug.Debugw("tx.monitor.retry", "tx_id", created.TxID, "tx_hash", txh, "attempt", i+1, "error", err)
				time.Sleep(backoff)
				if backoff < 30*time.Second {
					backoff *= 2
				}
			}
			sug.Warnw("tx.monitor.giveup", "tx_id", created.TxID, "tx_hash", txh)
		}(txHash)

		return nil
	}

	topic := "TxCreated"
	w := eventbus.NewWorker(bus, eventbus.WorkerConfig{
		Topic:        topic,
		BufferSize:   200,
		Parallelism:  2,
		MaxRetries:   5,
		RetryBackoff: 2 * time.Second,
	}, handler)

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			logger.Info("worker.start", zap.String("topic", topic))
			return w.Start(ctx)
		},
		OnStop: func(ctx context.Context) error {
			w.Stop()
			logger.Info("worker.stop", zap.String("topic", topic))
			return nil
		},
	})
}
