package app

import (
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	eth "EthereumConnectorService/internal/adapters/ethereum_rpc"
	"EthereumConnectorService/internal/adapters/postgres"
	wallet "EthereumConnectorService/internal/adapters/wallet"
	"EthereumConnectorService/internal/config"
	"EthereumConnectorService/internal/domain/ports"
)

// OpenPostgresDB opens a sqlx DB using DATABASE_URL. If DATABASE_URL is empty,
// returns (nil, nil) so callers can fall back to in-memory implementations.
func OpenPostgresDB() (*sqlx.DB, error) {
	dsn := "host=localhost port=5432 user=ecs password=secret dbname=ecs sslmode=disable"

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func ProvidePostgresRepo(db *sqlx.DB) (ports.TxRepositoryPort, error) {
	if db == nil {
		return postgres.NewPostgresRepo(nil), nil
	}
	return postgres.NewPostgresRepo(db), nil
}

func ProvideEVMRPCMap() (map[string]string, error) {
	// Load mapping from config env helper. If empty, return nil so caller can decide fallback.
	cfg := config.LoadFromEnv()
	if len(cfg.ChainRPC) == 0 {
		return nil, nil
	}
	return cfg.ChainRPC, nil
}

func ProvideEthereumRPC(logger *zap.Logger, mapping map[string]string) (ports.BlockchainTxSenderPort, ports.BlockchainQueryPort, error) {
	// Try to build ChainRouter from provided mapping; return explicit error so FX can decide.
	if len(mapping) == 0 {
		// no mapping; fallback to single-client NewFromEnv as before
		client, err := eth.NewFromEnv(logger)
		if err != nil {
			logger.Info("ethereum rpc not configured; using noop adapter", zap.Error(err))
			noop := eth.NewNoop()
			return noop, noop, nil
		}
		return client, client, nil
	}
	router, err := eth.NewChainRouter(mapping, logger)
	if err != nil {
		logger.Info("failed build chain router; using noop", zap.Error(err))
		noop := eth.NewNoop()
		return noop, noop, nil
	}
	return router, router, nil
}

func ProvideWalletSigner() (ports.WalletSignerPort, error) {
	// Try simple signer from env, otherwise fall back to noop for dev
	s, err := wallet.NewFromEnv()
	if err != nil {
		return nil, fmt.Errorf("wallet signer not configured: %w", err)
	}
	return s, nil
}

func ProvideHTTPServer() (interface{}, error) {
	// Construct HTTP server adapter if app wants it. We build it lazily in fx.Modules via NewHTTPServer.
	return nil, fmt.Errorf("http server adapter is provided via httpadapter.NewFiberServer; use fx.Provide(httpadapter.NewFiberServer) in Modules")
}

// Add these providers to Modules when ready. Example usage:
// fx.Provide(app.OpenPostgresDB, app.ProvidePostgresRepo, app.ProvideEthereumRPC, app.ProvideWalletSigner)
