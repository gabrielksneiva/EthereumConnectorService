package service

import (
	"context"
	"errors"
	"math/big"
	"testing"
	"time"

	"EthereumConnectorService/internal/domain/entity"

	"go.uber.org/zap"
)

// --- Mocks -----------------------------------------------------------------
type mockRepo struct {
	saved   *entity.Transaction
	byID    map[string]*entity.Transaction
	byHash  map[string]*entity.Transaction
	updated map[string][]interface{}
}

func (m *mockRepo) Save(ctx context.Context, tx *entity.Transaction) error {
	if m.saved == nil {
		m.saved = tx
	}
	if m.byID == nil {
		m.byID = map[string]*entity.Transaction{}
	}
	m.byID[tx.ID] = tx
	return nil
}
func (m *mockRepo) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	if m.updated == nil {
		m.updated = map[string][]interface{}{}
	}
	m.updated[txID] = append(m.updated[txID], status)
	if tx, ok := m.byID[txID]; ok {
		tx.Status = status
	}
	return nil
}
func (m *mockRepo) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	if m.byID == nil {
		return nil, errors.New("not found")
	}
	tx, ok := m.byID[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return tx, nil
}
func (m *mockRepo) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	if m.byHash == nil {
		return nil, nil
	}
	return m.byHash[hash], nil
}
func (m *mockRepo) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	var out []*entity.Transaction
	for _, tx := range m.byID {
		if tx.Status == entity.TxStatusPending {
			out = append(out, tx)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

type mockSigner struct {
	bytes []byte
	err   error
}

func (m *mockSigner) SignTransaction(ctx context.Context, tx *entity.Transaction) ([]byte, error) {
	return m.bytes, m.err
}
func (m *mockSigner) Address(ctx context.Context) (string, error)               { return "0xaddr", nil }
func (m *mockSigner) SignHash(ctx context.Context, hash []byte) ([]byte, error) { return nil, nil }

type mockSender struct {
	txHash string
	err    error
}

func (m *mockSender) SendRawTransaction(ctx context.Context, signedTx []byte) (string, error) {
	return m.txHash, m.err
}
func (m *mockSender) SendRawTransactionHex(ctx context.Context, signedTxHex string) (string, error) {
	return m.txHash, m.err
}

type mockQuery struct {
	receipt *entity.Receipt
	err     error
}

func (m *mockQuery) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	return nil, nil
}
func (m *mockQuery) GetNonce(ctx context.Context, address string) (uint64, error) { return 0, nil }
func (m *mockQuery) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return m.receipt, m.err
}
func (m *mockQuery) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	return nil, nil
}
func (m *mockQuery) GetBlockNumber(ctx context.Context) (uint64, error) { return 0, nil }

type mockPublisher struct{ published []entity.Event }

func (m *mockPublisher) Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error {
	m.published = append(m.published, evt)
	return nil
}

// --- Tests -----------------------------------------------------------------
func TestCreateTransaction_nil(t *testing.T) {
	svc := NewTransactionService(&mockRepo{}, &mockSigner{}, &mockSender{}, &mockQuery{}, &mockPublisher{}, zap.NewNop())
	if err := svc.CreateTransaction(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil tx")
	}
}

func TestCreateTransaction_success(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{}}
	pub := &mockPublisher{}
	svc := NewTransactionService(repo, &mockSigner{}, &mockSender{}, &mockQuery{}, pub, zap.NewNop())
	tx := &entity.Transaction{ID: "t1"}
	if err := svc.CreateTransaction(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	if tx.Status != entity.TxStatusPending {
		t.Fatalf("expected pending, got %v", tx.Status)
	}
	if len(pub.published) == 0 {
		t.Fatalf("expected event published")
	}
}

func TestSignAndSend_notfound_and_invalidstate(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{}}
	svc := NewTransactionService(repo, &mockSigner{}, &mockSender{}, &mockQuery{}, &mockPublisher{}, zap.NewNop())
	_, err := svc.SignAndSend(context.Background(), "no")
	if err != ErrTxNotFound {
		t.Fatalf("expected ErrTxNotFound, got %v", err)
	}

	repo.byID["x"] = &entity.Transaction{ID: "x", Status: entity.TxStatusSent}
	_, err = svc.SignAndSend(context.Background(), "x")
	if err != ErrInvalidTxState {
		t.Fatalf("expected ErrInvalidTxState, got %v", err)
	}
}

func TestSignAndSend_signFail_and_sendFail_and_success(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{"a": {ID: "a", Status: entity.TxStatusPending}}}
	pub := &mockPublisher{}

	// signer fails
	svc := NewTransactionService(repo, &mockSigner{nil, errors.New("signerr")}, &mockSender{}, &mockQuery{}, pub, zap.NewNop())
	_, err := svc.SignAndSend(context.Background(), "a")
	if err == nil {
		t.Fatal("expected sign error")
	}

	// signer succeed but sender fails
	repo.byID["b"] = &entity.Transaction{ID: "b", Status: entity.TxStatusPending}
	svc2 := NewTransactionService(repo, &mockSigner{[]byte{1, 2, 3}, nil}, &mockSender{"", errors.New("senderr")}, &mockQuery{}, pub, zap.NewNop())
	_, err = svc2.SignAndSend(context.Background(), "b")
	if err == nil {
		t.Fatal("expected send error")
	}

	// success
	repo.byID["c"] = &entity.Transaction{ID: "c", Status: entity.TxStatusPending}
	svc3 := NewTransactionService(repo, &mockSigner{[]byte{4, 5}, nil}, &mockSender{"0xHASH", nil}, &mockQuery{}, pub, zap.NewNop())
	h, err := svc3.SignAndSend(context.Background(), "c")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h != "0xHASH" {
		t.Fatalf("expected txhash, got %s", h)
	}
}

func TestMonitorConfirmation_notfound_and_confirmed(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{"t": {ID: "t", Status: entity.TxStatusSent}}}
	pub := &mockPublisher{}
	// no receipt
	svc := NewTransactionService(repo, &mockSigner{}, &mockSender{}, &mockQuery{nil, nil}, pub, zap.NewNop())
	_, err := svc.MonitorConfirmation(context.Background(), "h1")
	if err != ErrReceiptNotFound {
		t.Fatalf("expected ErrReceiptNotFound, got %v", err)
	}

	// found
	r := &entity.Receipt{TxHash: "h2", BlockNumber: 123}
	repo.byHash = map[string]*entity.Transaction{"h2": {ID: "txh2", Status: entity.TxStatusSent}}
	svc2 := NewTransactionService(repo, &mockSigner{}, &mockSender{}, &mockQuery{r, nil}, pub, zap.NewNop())
	got, err := svc2.MonitorConfirmation(context.Background(), "h2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.BlockNumber != 123 {
		t.Fatalf("unexpected block number")
	}
	// allow a small time window for confirmed at update
	time.Sleep(5 * time.Millisecond)
}

func TestGetByID_ListPending(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{"p": {ID: "p", Status: entity.TxStatusPending}}}
	svc := NewTransactionService(repo, &mockSigner{}, &mockSender{}, &mockQuery{}, &mockPublisher{}, zap.NewNop())
	tx, err := svc.GetByID(context.Background(), "p")
	if err != nil || tx == nil {
		t.Fatalf("expected tx, got err %v", err)
	}
	list, err := svc.ListPending(context.Background(), 10)
	if err != nil || len(list) == 0 {
		t.Fatalf("expected pending list, got %v err %v", list, err)
	}
}
