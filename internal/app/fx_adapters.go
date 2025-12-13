package app

import (
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	eth "EthereumConnectorService/internal/adapters/ethereum_rpc"
	"EthereumConnectorService/internal/adapters/postgres"
	wallet "EthereumConnectorService/internal/adapters/wallet"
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

func ProvideEthereumRPC(logger *zap.Logger) (ports.BlockchainTxSenderPort, ports.BlockchainQueryPort, error) {
	// Try to build RPC adapter from environment; return explicit error so FX can decide.
	client, err := eth.NewFromEnv(logger)
	if err != nil {
		logger.Info("ethereum rpc not configured; using noop adapter", zap.Error(err))
		noop := eth.NewNoop()
		return noop, noop, nil
	}
	return client, client, nil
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
