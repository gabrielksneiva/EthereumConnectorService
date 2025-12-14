package app

import (
	"context"

	"github.com/jmoiron/sqlx"

	"EthereumConnectorService/internal/adapters/eventbus"
	httpadapter "EthereumConnectorService/internal/adapters/http"
	"EthereumConnectorService/internal/domain/service"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Modules exports the core FX options for the application.
// Add other modules (Postgres, HTTP server, Ethereum provider) into this option
// so the application's main can simply call `fx.New(app.Modules)`.
var Modules = fx.Options(
	fx.Provide(
		NewZapLogger,
		NewRegistry,
		eventbus.NewEventBus,
		eventbus.NewBusPublisher,
		OpenPostgresDB,
		ProvidePostgresRepo,
		ProvideEVMRPCMap,
		service.NewTransactionService,
		ProvideEthereumRPC,
		ProvideWalletSigner,
		httpadapter.NewFiberServer,
	),
	fx.Invoke(registerLifecycle, RegisterWorkers, func(lc fx.Lifecycle, db *sqlx.DB, logger *zap.Logger) {
		if db == nil {
			return
		}
		lc.Append(fx.Hook{
			OnStop: func(ctx context.Context) error {
				logger.Info("closing postgres db")
				return db.Close()
			},
		})
	}),
	// start HTTP server lifecycle (fiber)
	fx.Invoke(func(lc fx.Lifecycle, h *httpadapter.FiberServer) { h.Start(lc) }),
)

func NewZapLogger() (*zap.Logger, error) {
	return zap.NewProduction()
}

func registerLifecycle(lc fx.Lifecycle, bus *eventbus.EventBus, logger *zap.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			logger.Info("eventbus: starting")
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("eventbus: stopping")
			if err := bus.Shutdown(ctx); err != nil {
				logger.Warn("eventbus shutdown error", zap.Error(err))
			}
			_ = logger.Sync()
			return nil
		},
	})
}
