package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"math/big"

	"EthereumConnectorService/internal/adapters/eventbus"
	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/service"
)

// minimal mocks
type repoFake struct {
	mu      sync.Mutex
	updated []entity.TxStatus
}

func (r *repoFake) Save(ctx context.Context, tx *entity.Transaction) error { return nil }
func (r *repoFake) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updated = append(r.updated, status)
	return nil
}
func (r *repoFake) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	return &entity.Transaction{ID: id, Status: entity.TxStatusPending}, nil
}
func (r *repoFake) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	return &entity.Transaction{ID: "tx-from-hash"}, nil
}
func (r *repoFake) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return nil, nil
}

type signerFake struct{}

func (s *signerFake) SignTransaction(ctx context.Context, tx *entity.Transaction) ([]byte, error) {
	return []byte{0x1}, nil
}
func (s *signerFake) Address(ctx context.Context) (string, error)               { return "0x0", nil }
func (s *signerFake) SignHash(ctx context.Context, hash []byte) ([]byte, error) { return nil, nil }

type senderFake struct{}

func (s *senderFake) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	return "0xdead", nil
}
func (s *senderFake) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
	return "0xdead", nil
}

type queryFake struct{}

func (q *queryFake) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	return nil, nil
}
func (q *queryFake) GetNonce(ctx context.Context, address string) (uint64, error) { return 0, nil }
func (q *queryFake) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return &entity.Receipt{BlockNumber: 123}, nil
}
func (q *queryFake) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	return nil, nil
}
func (q *queryFake) GetBlockNumber(ctx context.Context) (uint64, error) { return 0, nil }
func (q *queryFake) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return big.NewInt(1), big.NewInt(2), nil
}

type publisherFake struct{}

func (p *publisherFake) Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error {
	return nil
}

func TestRegisterWorkers_EndToEnd(t *testing.T) {
	// setup
	repo := &repoFake{}
	txSvc := service.NewTransactionService(repo, &signerFake{}, &senderFake{}, &queryFake{}, &publisherFake{}, zap.NewNop())
	bus := eventbus.NewEventBus(zap.NewNop())

	fl := &fakeLC2{}
	RegisterWorkers(fl, bus, txSvc, zap.NewNop())
	if len(fl.hooks) == 0 {
		t.Fatalf("expected hook")
	}
	h := fl.hooks[0]

	// start workers
	if err := h.OnStart(context.Background()); err != nil {
		t.Fatalf("OnStart failed: %v", err)
	}

	// publish event
	evt := entity.TxCreatedEvent{BaseEvent: entity.BaseEvent{When: time.Now()}, TxID: "tx1"}
	if err := bus.Publish(context.Background(), evt); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	// wait briefly for processing (SignAndSend runs synchronously in handler, MonitorConfirmation runs in background)
	time.Sleep(200 * time.Millisecond)

	// ensure repo saw updates (we expect at least one update)
	repo.mu.Lock()
	n := len(repo.updated)
	repo.mu.Unlock()
	if n == 0 {
		t.Fatalf("expected repo updates from worker, got 0")
	}

	// stop
	if err := h.OnStop(context.Background()); err != nil {
		t.Fatalf("OnStop failed: %v", err)
	}
}

func TestRegisterWorkers_IgnoresOtherEventTypes(t *testing.T) {
	repo := &repoFake{}
	txSvc := service.NewTransactionService(repo, &signerFake{}, &senderFake{}, &queryFake{}, &publisherFake{}, zap.NewNop())
	bus := eventbus.NewEventBus(zap.NewNop())

	fl := &fakeLC2{}
	RegisterWorkers(fl, bus, txSvc, zap.NewNop())
	h := fl.hooks[0]
	if err := h.OnStart(context.Background()); err != nil {
		t.Fatalf("OnStart failed: %v", err)
	}

	// publish a TxSignedEvent which should be ignored by the handler
	evt := entity.TxSignedEvent{BaseEvent: entity.BaseEvent{When: time.Now()}, TxID: "tx1", TxHash: "0x1"}
	if err := bus.Publish(context.Background(), evt); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	time.Sleep(100 * time.Millisecond)
	repo.mu.Lock()
	n := len(repo.updated)
	repo.mu.Unlock()
	if n != 0 {
		t.Fatalf("expected no updates for non-TxCreated events, got %d", n)
	}

	if err := h.OnStop(context.Background()); err != nil {
		t.Fatalf("OnStop failed: %v", err)
	}
}
