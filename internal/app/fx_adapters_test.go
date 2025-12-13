package app

import (
	eth "EthereumConnectorService/internal/adapters/ethereum_rpc"
	pg "EthereumConnectorService/internal/adapters/postgres"
	wallet "EthereumConnectorService/internal/adapters/wallet"
	"EthereumConnectorService/internal/domain/ports"
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestProvideFactories_NoPanic(t *testing.T) {
	// Basic smoke test to call provider helpers and ensure types are created

	// ProvideEthereumRPC: use a noop RPC constructor if available
	noop := eth.NewNoop()
	require.NotNil(t, noop)

	// ProvideWalletSigner: attempt to create a wallet signer using package constructor
	s, err := wallet.NewFromEnv()
	if err == nil {
		require.NotNil(t, s)
		addr, err := s.Address(context.Background())
		require.NoError(t, err)
		require.NotEmpty(t, addr)
	}

	// ProvidePostgresRepo: create repo with a nil *sqlx.DB parameter (nil typed)
	repo := pg.NewPostgresRepo(nil)
	require.NotNil(t, repo)

	// Registry basic operations
	r := NewRegistry()
	require.NotNil(t, r)
	if s != nil {
		r.RegisterSigner("test", func() (ports.WalletSignerPort, error) { return s, nil })
		got, err := r.GetSigner("test")
		require.NoError(t, err)
		require.Equal(t, s, got)
	}

	// sanity-check uuid generation used in some providers
	_ = uuid.New()
}

func TestProvidePostgresRepo_Nil(t *testing.T) {
	repo, err := ProvidePostgresRepo(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo == nil {
		t.Fatalf("expected non-nil repo")
	}
}

func TestProvidePostgresRepo_WithDB(t *testing.T) {
	sqlDB, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	db := sqlx.NewDb(sqlDB, "pgx")
	defer db.Close()

	repo, err := ProvidePostgresRepo(db)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo == nil {
		t.Fatalf("expected non-nil repo")
	}
}

func TestProvideEthereumRPC(t *testing.T) {
	send, query, err := ProvideEthereumRPC(zap.NewNop())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if send == nil || query == nil {
		t.Fatalf("expected non-nil clients")
	}
}

func TestProvideWalletSigner(t *testing.T) {
	s, err := ProvideWalletSigner()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s == nil {
		t.Fatalf("expected signer")
	}
}

func TestProvideHTTPServer(t *testing.T) {
	_, err := ProvideHTTPServer()
	if err == nil {
		t.Fatalf("expected error from ProvideHTTPServer")
	}
}
