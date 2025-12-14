package app

import (
	"context"
	"strings"
	"testing"

	eth "EthereumConnectorService/internal/adapters/ethereum_rpc"
	"EthereumConnectorService/internal/adapters/eventbus"
	wallet "EthereumConnectorService/internal/adapters/wallet"
	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"
	"EthereumConnectorService/internal/domain/service"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// package-level helpers and mocks used by tests
type fakeLC struct{ hooks []fx.Hook }

func (f *fakeLC) Append(h fx.Hook) { f.hooks = append(f.hooks, h) }

type fakeLC2 struct{ hooks []fx.Hook }

func (f *fakeLC2) Append(h fx.Hook) { f.hooks = append(f.hooks, h) }

type repoMock struct{}

func (r *repoMock) Save(ctx context.Context, tx *entity.Transaction) error { return nil }
func (r *repoMock) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	return nil
}
func (r *repoMock) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	return nil, nil
}
func (r *repoMock) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	return nil, nil
}
func (r *repoMock) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return nil, nil
}

func TestRegistry_RegisterAndGetSigner(t *testing.T) {
	r := NewRegistry()
	_, err := r.GetSigner("missing")
	if err == nil {
		t.Fatalf("expected error when signer missing")
	}

	r.RegisterSigner("s", func() (ports.WalletSignerPort, error) { return nil, nil })
	_, err = r.GetSigner("s")
	if err != nil {
		t.Fatalf("expected factory to return nil without error: %v", err)
	}
}

func TestNewZapLoggerAndLifecycleRegistration(t *testing.T) {
	// NewZapLogger
	l, err := NewZapLogger()
	if err != nil || l == nil {
		t.Fatalf("NewZapLogger error: %v", err)
	}

	// registerLifecycle should append a hook
	fl := &fakeLC{}
	bus := eventbus.NewEventBus(zap.NewNop())
	registerLifecycle(fl, bus, zap.NewNop())
	if len(fl.hooks) == 0 {
		t.Fatalf("expected registerLifecycle to append a hook")
	}
	h := fl.hooks[0]
	if h.OnStart == nil || h.OnStop == nil {
		t.Fatalf("expected hook to have OnStart and OnStop")
	}
	// exercise OnStart and OnStop
	if err := h.OnStart(context.Background()); err != nil {
		t.Fatalf("OnStart failed: %v", err)
	}
	if err := h.OnStop(context.Background()); err != nil {
		t.Fatalf("OnStop failed: %v", err)
	}
}

func TestErrFactoryNotFound_Message(t *testing.T) {
	msg := ErrFactoryNotFound("myfactory").Error()
	if !strings.Contains(msg, "myfactory") {
		t.Fatalf("expected error message to include factory name, got %s", msg)
	}
}

func TestRegisterWorkers_AppendsHook(t *testing.T) {
	// build a minimal TransactionService using service.NewTransactionService with simple mocks
	// reuse service.NewTransactionService requires these interfaces; create trivial implementations
	repo := &repoMock{}
	// we won't call methods on txSvc in this test, only need a *service.TransactionService object
	txSvc := service.NewTransactionService(repo, nil, nil, nil, nil, zap.NewNop())

	fl := &fakeLC2{}
	bus := eventbus.NewEventBus(zap.NewNop())
	RegisterWorkers(fl, bus, txSvc, zap.NewNop())
	if len(fl.hooks) == 0 {
		t.Fatalf("expected RegisterWorkers to append a hook")
	}
	h := fl.hooks[0]
	if h.OnStart == nil || h.OnStop == nil {
		t.Fatalf("expected worker hook to have OnStart and OnStop")
	}
	// call OnStart then OnStop to exercise worker lifecycle
	if err := h.OnStart(context.Background()); err != nil {
		t.Fatalf("worker OnStart failed: %v", err)
	}
	if err := h.OnStop(context.Background()); err != nil {
		t.Fatalf("worker OnStop failed: %v", err)
	}
}

func TestProvideAdaptersAndWallet(t *testing.T) {
	// ProvidePostgresRepo with nil should return a repo (backed by postgres.NewPostgresRepo)
	repo, err := ProvidePostgresRepo(nil)
	if err != nil {
		t.Fatalf("ProvidePostgresRepo returned error: %v", err)
	}
	if repo == nil {
		t.Fatalf("expected repo instance even with nil db")
	}

	// ProvideEthereumRPC should return adapters (uses NewFromEnv)
	sender, query, err := ProvideEthereumRPC(zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("ProvideEthereumRPC returned error: %v", err)
	}
	if sender == nil || query == nil {
		t.Fatalf("expected non-nil adapters from ProvideEthereumRPC")
	}

	// ProvideWalletSigner should construct a signer from env (function uses a fixed key)
	ws, err := ProvideWalletSigner()
	if err != nil {
		t.Fatalf("ProvideWalletSigner returned error: %v", err)
	}
	if ws == nil {
		t.Fatalf("expected wallet signer instance")
	}

	// ProvideHTTPServer should return an error explaining how to provide the server
	_, err = ProvideHTTPServer()
	if err == nil {
		t.Fatalf("ProvideHTTPServer expected to return an error describing provider usage")
	}
}

func TestOpenPostgresDB_Failure(t *testing.T) {
	// OpenPostgresDB should return an error when no DB is available (default dsn points to localhost)
	_, err := OpenPostgresDB()
	if err == nil {
		t.Fatalf("expected error opening postgres DB when none available")
	}
}

// Smoke test exercising small constructors across packages to increase coverage.
func TestSmoke_Constructors(t *testing.T) {
	// logger
	l, err := NewZapLogger()
	if err != nil {
		t.Fatalf("NewZapLogger err: %v", err)
	}
	_ = l.Sync()

	// registry basic usage
	r := NewRegistry()
	r.RegisterSigner("s1", func() (ports.WalletSignerPort, error) { return nil, nil })

	// eventbus simple publish
	b := eventbus.NewEventBus(zap.NewNop())
	_ = b.Publish(context.Background(), entity.TxCreatedEvent{})

	// ethereum noop
	n := eth.NewNoop()
	if _, err := n.GetBalance(context.Background(), "0x0"); err == nil {
		t.Fatalf("expected unsupported from noop GetBalance")
	}

	// wallet.New with known test key should succeed
	key := "60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83"
	s, err := wallet.New(key)
	if err != nil {
		t.Fatalf("wallet.New err: %v", err)
	}
	if _, err := s.Address(context.Background()); err != nil {
		t.Fatalf("wallet.Address err: %v", err)
	}

	// eventbus shutdown should not error
	if err := b.Shutdown(context.Background()); err != nil {
		t.Fatalf("eventbus shutdown: %v", err)
	}
}
