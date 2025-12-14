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

func (m *mockSender) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	return m.txHash, m.err
}
func (m *mockSender) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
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
func (m *mockQuery) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return big.NewInt(1), big.NewInt(2), nil
}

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
	_, err := svc.SignAndSend(context.Background(), "no", "")
	if err != ErrTxNotFound {
		t.Fatalf("expected ErrTxNotFound, got %v", err)
	}

	repo.byID["x"] = &entity.Transaction{ID: "x", Status: entity.TxStatusSent}
	_, err = svc.SignAndSend(context.Background(), "x", "")
	if err != ErrInvalidTxState {
		t.Fatalf("expected ErrInvalidTxState, got %v", err)
	}
}

func TestSignAndSend_signFail_and_sendFail_and_success(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{"a": {ID: "a", Status: entity.TxStatusPending}}}
	pub := &mockPublisher{}

	// signer fails
	svc := NewTransactionService(repo, &mockSigner{nil, errors.New("signerr")}, &mockSender{}, &mockQuery{}, pub, zap.NewNop())
	_, err := svc.SignAndSend(context.Background(), "a", "")
	if err == nil {
		t.Fatal("expected sign error")
	}

	// signer succeed but sender fails
	repo.byID["b"] = &entity.Transaction{ID: "b", Status: entity.TxStatusPending}
	svc2 := NewTransactionService(repo, &mockSigner{[]byte{1, 2, 3}, nil}, &mockSender{"", errors.New("senderr")}, &mockQuery{}, pub, zap.NewNop())
	_, err = svc2.SignAndSend(context.Background(), "b", "")
	if err == nil {
		t.Fatal("expected send error")
	}

	// success
	repo.byID["c"] = &entity.Transaction{ID: "c", Status: entity.TxStatusPending}
	svc3 := NewTransactionService(repo, &mockSigner{[]byte{4, 5}, nil}, &mockSender{"0xHASH", nil}, &mockQuery{}, pub, zap.NewNop())
	h, err := svc3.SignAndSend(context.Background(), "c", "")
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

// --- Additional helper tests ---------------------------------------------
func TestSignerAddress_noSigner_and_success(t *testing.T) {
	svc := NewTransactionService(&mockRepo{}, nil, &mockSender{}, &mockQuery{}, &mockPublisher{}, zap.NewNop())
	if _, err := svc.SignerAddress(context.Background()); err == nil {
		t.Fatalf("expected error when signer not configured")
	}

	svc2 := NewTransactionService(&mockRepo{}, &mockSigner{}, &mockSender{}, &mockQuery{}, &mockPublisher{}, zap.NewNop())
	addr, err := svc2.SignerAddress(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if addr != "0xaddr" {
		t.Fatalf("unexpected address: %s", addr)
	}
}

type fakeQueryBN struct {
	nonce uint64
	bal   *big.Int
	err   error
}

func (f *fakeQueryBN) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.bal, nil
}
func (f *fakeQueryBN) GetNonce(ctx context.Context, address string) (uint64, error) {
	return f.nonce, f.err
}
func (f *fakeQueryBN) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return nil, nil
}
func (f *fakeQueryBN) GetLogs(ctx context.Context, filter entity.LogFilter) ([]entity.Log, error) {
	return nil, nil
}
func (f *fakeQueryBN) GetBlockNumber(ctx context.Context) (uint64, error) { return 0, nil }
func (f *fakeQueryBN) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return big.NewInt(1), big.NewInt(2), nil
}

func TestNextNonce_noQuery_and_success(t *testing.T) {
	svc := NewTransactionService(&mockRepo{}, &mockSigner{}, &mockSender{}, nil, &mockPublisher{}, zap.NewNop())
	if _, err := svc.NextNonce(context.Background(), "0x1"); err == nil {
		t.Fatalf("expected error when query port not configured")
	}

	q := &fakeQueryBN{nonce: 42}
	svc2 := NewTransactionService(&mockRepo{}, &mockSigner{}, &mockSender{}, q, &mockPublisher{}, zap.NewNop())
	n, err := svc2.NextNonce(context.Background(), "0x1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n != 42 {
		t.Fatalf("expected nonce 42, got %d", n)
	}
}

func TestBalance_noQuery_and_success(t *testing.T) {
	svc := NewTransactionService(&mockRepo{}, &mockSigner{}, &mockSender{}, nil, &mockPublisher{}, zap.NewNop())
	if _, err := svc.Balance(context.Background(), "0x1"); err == nil {
		t.Fatalf("expected error when query port not configured")
	}

	q := &fakeQueryBN{bal: big.NewInt(12345)}
	svc2 := NewTransactionService(&mockRepo{}, &mockSigner{}, &mockSender{}, q, &mockPublisher{}, zap.NewNop())
	b, err := svc2.Balance(context.Background(), "0x1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.Cmp(big.NewInt(12345)) != 0 {
		t.Fatalf("unexpected balance: %s", b.String())
	}
}

// --- SignAndSend additional cases ----------------------------------------
func TestSignAndSend_insufficientBalance(t *testing.T) {
	// repo with tx that has From set, small balance will cause insufficient
	repo := &mockRepo{byID: map[string]*entity.Transaction{"txb": {ID: "txb", Status: entity.TxStatusPending, From: "0xfrom", Value: big.NewInt(1), Gas: 1}}}
	pub := &mockPublisher{}
	q := &fakeQueryBN{bal: big.NewInt(1)} // balance 1, cost will be >1
	svc := NewTransactionService(repo, &mockSigner{[]byte{1}, nil}, &mockSender{}, q, pub, zap.NewNop())
	_, err := svc.SignAndSend(context.Background(), "txb", "")
	if err == nil {
		t.Fatalf("expected insufficient balance error")
	}
	// ensure status updated to failed
	ups, ok := repo.updated["txb"]
	if !ok || len(ups) == 0 {
		t.Fatalf("expected repo.UpdateStatus called")
	}
}

type retrySender struct{ calls int }

func (r *retrySender) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	r.calls++
	if r.calls == 1 {
		return "", errors.New("nonce too low")
	}
	return "0xOK", nil
}
func (r *retrySender) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
	return "", nil
}

func TestSignAndSend_nonceRetry_success(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{"r": {ID: "r", Status: entity.TxStatusPending, From: "0xfrom", Gas: 1}}}
	pub := &mockPublisher{}
	q := &fakeQueryBN{nonce: 7, bal: big.NewInt(100000)}
	sender := &retrySender{}
	svc := NewTransactionService(repo, &mockSigner{[]byte{9}, nil}, sender, q, pub, zap.NewNop())
	h, err := svc.SignAndSend(context.Background(), "r", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h != "0xOK" {
		t.Fatalf("unexpected hash: %s", h)
	}
}

func TestSignAndSend_retryAllFail_FinalFailure(t *testing.T) {
	// sender always returns nonce-related error -> service should retry then mark failed
	repo := &mockRepo{byID: map[string]*entity.Transaction{"z": {ID: "z", Status: entity.TxStatusPending, From: "0xfrom", Gas: 1}}}
	pub := &mockPublisher{}
	q := &fakeQueryBN{nonce: 1, bal: big.NewInt(100000)}
	sender := &mockSender{"", errors.New("nonce too low")}
	svc := NewTransactionService(repo, &mockSigner{[]byte{1, 2}, nil}, sender, q, pub, zap.NewNop())
	_, err := svc.SignAndSend(context.Background(), "z", "")
	if err == nil {
		t.Fatalf("expected final failure after retries")
	}
	// ensure repo updated to failed
	ups, ok := repo.updated["z"]
	if !ok || len(ups) == 0 {
		t.Fatalf("expected repo.UpdateStatus called for failure")
	}
}

type feeFailQuery struct{}

func (f *feeFailQuery) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	return big.NewInt(1000000), nil
}
func (f *feeFailQuery) GetNonce(ctx context.Context, address string) (uint64, error) { return 0, nil }
func (f *feeFailQuery) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return nil, nil
}
func (f *feeFailQuery) GetLogs(ctx context.Context, f2 entity.LogFilter) ([]entity.Log, error) {
	return nil, nil
}
func (f *feeFailQuery) GetBlockNumber(ctx context.Context) (uint64, error) { return 0, nil }
func (f *feeFailQuery) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return nil, nil, errors.New("rpc fail")
}

func TestSignAndSend_EstimateFeesFailButSendSucceeds(t *testing.T) {
	repo := &mockRepo{byID: map[string]*entity.Transaction{"f": {ID: "f", Status: entity.TxStatusPending, From: "0xfrom", Gas: 1}}}
	pub := &mockPublisher{}
	q := &feeFailQuery{}
	sender := &mockSender{"0xGOOD", nil}
	svc := NewTransactionService(repo, &mockSigner{[]byte{9}, nil}, sender, q, pub, zap.NewNop())
	h, err := svc.SignAndSend(context.Background(), "f", "")
	if err != nil {
		t.Fatalf("unexpected error despite fee estimate failure: %v", err)
	}
	if h != "0xGOOD" {
		t.Fatalf("unexpected hash: %s", h)
	}
}
