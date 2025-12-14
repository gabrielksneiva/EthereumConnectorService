package app

import (
	"EthereumConnectorService/internal/adapters/eventbus"
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// kept minimal to avoid duplicate test names; detailed provider tests live in fx_adapters_min_test.go
func TestFXAdapters_Min(t *testing.T) {}

func TestProvideEVMRPCMap_Env(t *testing.T) {
	prev := os.Getenv("EVM_RPC_MAP")
	defer os.Setenv("EVM_RPC_MAP", prev)
	_ = os.Setenv("EVM_RPC_MAP", `{"alpha":"https://a"}`)
	m, err := ProvideEVMRPCMap()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m == nil || m["alpha"] != "https://a" {
		t.Fatalf("unexpected map: %v", m)
	}
}

func TestProvideEVMRPCMap_Empty(t *testing.T) {
	prev := os.Getenv("EVM_RPC_MAP")
	defer os.Setenv("EVM_RPC_MAP", prev)
	_ = os.Setenv("EVM_RPC_MAP", "")
	m, err := ProvideEVMRPCMap()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m != nil {
		t.Fatalf("expected nil map when no EVM_RPC_MAP configured, got %v", m)
	}
}

func TestProvideEthereumRPC_NoMapping(t *testing.T) {
	s, q, err := ProvideEthereumRPC(zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s == nil || q == nil {
		t.Fatalf("expected non-nil clients")
	}
}

func TestProvideWalletSigner_Succeeds(t *testing.T) {
	s, err := ProvideWalletSigner()
	if err != nil {
		t.Fatalf("expected ProvideWalletSigner to succeed, got %v", err)
	}
	if s == nil {
		t.Fatalf("expected non-nil signer")
	}
}

func TestProvideHTTPServer_Error(t *testing.T) {
	_, err := ProvideHTTPServer()
	if err == nil {
		t.Fatalf("expected ProvideHTTPServer to return error indicating use of httpadapter.NewFiberServer")
	}
}

func TestProvidePostgresRepo_NilDB(t *testing.T) {
	r, err := ProvidePostgresRepo(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r == nil {
		t.Fatalf("expected repo instance")
	}
}

func TestProvideEthereumRPC_WithMapping(t *testing.T) {
	send, query, err := ProvideEthereumRPC(zap.NewNop(), map[string]string{"X": "https://example.local"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if send == nil || query == nil {
		t.Fatalf("expected non-nil adapters")
	}
}

func TestOpenPostgresDB_Error(t *testing.T) {
	// This will likely fail in CI where no local DB is available; expecting an error
	_, err := OpenPostgresDB()
	if err == nil {
		t.Fatalf("expected OpenPostgresDB to error when no DB is available")
	}
}

func TestRegisterLifecycle_AppendsHook(t *testing.T) {
	fl := &fakeLifecycle{}
	b := eventbus.NewEventBus(nil)
	logger, _ := zap.NewProduction()
	defer func() { _ = logger.Sync() }()
	registerLifecycle(fl, b, logger)
	if len(fl.hooks) == 0 {
		t.Fatalf("expected registerLifecycle to append a hook")
	}
	// invoke lifecycle hooks to exercise OnStart/OnStop paths
	if err := fl.hooks[0].OnStart(context.Background()); err != nil {
		t.Fatalf("OnStart returned error: %v", err)
	}
	if err := fl.hooks[0].OnStop(context.Background()); err != nil {
		t.Fatalf("OnStop returned error: %v", err)
	}
}

func TestProvidePostgresRepo_WithDB(t *testing.T) {
	dummy := &sqlx.DB{}
	r, err := ProvidePostgresRepo(dummy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r == nil {
		t.Fatalf("expected non-nil repo when db provided")
	}
}

func TestProvideWalletSigner_InvalidEnv(t *testing.T) {
	prev := os.Getenv("WALLET_PRIVATE_KEY")
	defer os.Setenv("WALLET_PRIVATE_KEY", prev)
	// set invalid hex to force wallet.New to fail
	_ = os.Setenv("WALLET_PRIVATE_KEY", "0xzz")
	_, err := ProvideWalletSigner()
	if err == nil {
		t.Fatalf("expected ProvideWalletSigner to return error for invalid WALLET_PRIVATE_KEY")
	}
}

// fakeLifecycle used by registerLifecycle test
type fakeLifecycle struct{ hooks []fx.Hook }

func (f *fakeLifecycle) Append(h fx.Hook) { f.hooks = append(f.hooks, h) }
