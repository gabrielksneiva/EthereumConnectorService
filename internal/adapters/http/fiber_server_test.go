package httpadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"
	"EthereumConnectorService/internal/domain/service"
	"math/big"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Minimal mocks to construct a TransactionService for the HTTP handlers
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
	return []*entity.Transaction{}, nil
}

type signerMock struct{}

func (s *signerMock) SignTransaction(ctx context.Context, tx *entity.Transaction) ([]byte, error) {
	return []byte{0x1}, nil
}
func (s *signerMock) Address(ctx context.Context) (string, error) { return "0xaddr", nil }
func (s *signerMock) SignHash(ctx context.Context, hash []byte) ([]byte, error) {
	return []byte{0x2}, nil
}

type senderMock struct{}

func (s *senderMock) SendRawTransaction(ctx context.Context, signedTx []byte) (string, error) {
	return "0xhash", nil
}
func (s *senderMock) SendRawTransactionHex(ctx context.Context, signedTxHex string) (string, error) {
	return "0xhash", nil
}

type queryMock struct{}

func (q *queryMock) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	return nil, nil
}
func (q *queryMock) GetNonce(ctx context.Context, address string) (uint64, error) { return 0, nil }
func (q *queryMock) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return nil, nil
}
func (q *queryMock) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	return nil, nil
}
func (q *queryMock) GetBlockNumber(ctx context.Context) (uint64, error) { return 0, nil }

type pubMock struct{}

func (p *pubMock) Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error {
	return nil
}

// repo implementations for error-path tests
type failRepo struct{}

func (f *failRepo) Save(ctx context.Context, tx *entity.Transaction) error {
	return errors.New("save failed")
}
func (f *failRepo) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	return nil
}
func (f *failRepo) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	return nil, nil
}
func (f *failRepo) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	return nil, nil
}
func (f *failRepo) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return nil, nil
}

type nfRepo struct{}

func (r *nfRepo) Save(ctx context.Context, tx *entity.Transaction) error { return nil }
func (r *nfRepo) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	return nil
}
func (r *nfRepo) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	return nil, errors.New("not found")
}
func (r *nfRepo) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	return nil, nil
}
func (r *nfRepo) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return nil, nil
}

// Adapter expects concrete *service.TransactionService; construct one with our mocks
func buildTxService() *service.TransactionService {
	repo := &repoMock{}
	signer := &signerMock{}
	sender := &senderMock{}
	query := &queryMock{}
	pub := &pubMock{}
	// adapt types to ports interfaces
	var repoPort ports.TxRepositoryPort = repo
	var signerPort ports.WalletSignerPort = signer
	var senderPort ports.BlockchainTxSenderPort = sender
	var queryPort ports.BlockchainQueryPort = query
	var pubPort ports.EventPublisherPort = pub
	return service.NewTransactionService(repoPort, signerPort, senderPort, queryPort, pubPort, zap.NewNop())
}

func TestFiberServer_health_and_create_transaction(t *testing.T) {
	txSvc := buildTxService()
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	// health
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	resp, _ := s.app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status %d", resp.StatusCode)
	}

	// create transaction
	body := map[string]string{"to": "0x0000000000000000000000000000000000000001", "value": "1"}
	b, _ := json.Marshal(body)
	req2 := httptest.NewRequest(http.MethodPost, "/v1/transaction", bytes.NewReader(b))
	req2.Header.Set("Content-Type", "application/json")
	resp2, _ := s.app.Test(req2)
	if resp2.StatusCode != http.StatusAccepted {
		t.Fatalf("create tx status %d", resp2.StatusCode)
	}
}

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()
	s, err := NewFiberServer(nil, nil)
	if err != nil {
		t.Fatalf("construct server: %v", err)
	}
	app := s.app

	req := httptest.NewRequest("GET", "/v1/health", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 got %d", resp.StatusCode)
	}
}

// minimal in-memory repo for tests
type memRepo struct {
	store map[string]*entity.Transaction
}

func (m *memRepo) Save(ctx context.Context, tx *entity.Transaction) error {
	if m.store == nil {
		m.store = map[string]*entity.Transaction{}
	}
	m.store[tx.ID] = tx
	return nil
}
func (m *memRepo) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	return nil
}
func (m *memRepo) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	if v, ok := m.store[id]; ok {
		return v, nil
	}
	return nil, nil
}
func (m *memRepo) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	return nil, nil
}
func (m *memRepo) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return nil, nil
}

type nopPublisher struct{}

func (n nopPublisher) Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error {
	return nil
}

func TestPostAndGetTransaction(t *testing.T) {
	t.Parallel()
	repo := &memRepo{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPublisher{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	// POST /v1/transaction
	body := map[string]string{"to": "0xabc", "value": "123"}
	bb, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(bb))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("post request failed: %v", err)
	}
	if resp.StatusCode != 202 {
		t.Fatalf("expected 202 got %d", resp.StatusCode)
	}

	// read response id
	var res map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&res)
	id := res["id"]
	if id == "" {
		t.Fatalf("missing id")
	}

	// GET /v1/transaction/:id
	req2 := httptest.NewRequest("GET", "/v1/transaction/"+id, nil)
	resp2, err := srv.app.Test(req2)
	if err != nil {
		t.Fatalf("get request failed: %v", err)
	}
	if resp2.StatusCode != 200 {
		t.Fatalf("expected 200 got %d", resp2.StatusCode)
	}
}

type memRepo2 struct {
	store map[string]*entity.Transaction
}

func (m *memRepo2) Save(ctx context.Context, tx *entity.Transaction) error {
	if m.store == nil {
		m.store = map[string]*entity.Transaction{}
	}
	m.store[tx.ID] = tx
	return nil
}
func (m *memRepo2) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	return nil
}
func (m *memRepo2) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	if v, ok := m.store[id]; ok {
		return v, nil
	}
	return nil, nil
}
func (m *memRepo2) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	return nil, nil
}
func (m *memRepo2) ListPending(ctx context.Context, limit int) ([]*entity.Transaction, error) {
	return nil, nil
}

type nopPub struct{}

func (nopPub) Publish(ctx context.Context, evt entity.Event, logger *zap.Logger) error { return nil }

func TestPostInvalidBodyReturns400(t *testing.T) {
	t.Parallel()
	repo := &memRepo2{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPub{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader([]byte("not-json")))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 got %d", resp.StatusCode)
	}
}

func TestPostWithBadDataIgnored(t *testing.T) {
	t.Parallel()
	repo := &memRepo2{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPub{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	// send Data with invalid hex; handler should ignore and still accept
	body := map[string]string{"to": "0xabc", "value": "1", "data": "0xzz"}
	bb, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(bb))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("post request failed: %v", err)
	}
	if resp.StatusCode != 202 {
		t.Fatalf("expected 202 got %d", resp.StatusCode)
	}
}

func TestGetMissingIDReturns400(t *testing.T) {
	t.Parallel()
	repo := &memRepo2{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPub{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	req := httptest.NewRequest("GET", "/v1/transaction/", nil)
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != 400 && resp.StatusCode != 404 && resp.StatusCode != 405 {
		t.Fatalf("expected 400/404/405 got %d", resp.StatusCode)
	}
}

// fake lifecycle to capture appended hooks
type fakeLifecycle struct {
	hooks []fx.Hook
}

func (f *fakeLifecycle) Append(h fx.Hook) {
	f.hooks = append(f.hooks, h)
}

func TestStart_AppendsHook(t *testing.T) {
	t.Parallel()
	txSvc := buildTxService()
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	fl := &fakeLifecycle{}
	s.Start(fl)
	if len(fl.hooks) == 0 {
		t.Fatalf("expected hook appended to lifecycle")
	}
	// ensure OnStart and OnStop are set (do not invoke to avoid network binds)
	h := fl.hooks[0]
	if h.OnStart == nil || h.OnStop == nil {
		t.Fatalf("expected both OnStart and OnStop to be non-nil")
	}
}

func TestStart_InvokeHooks(t *testing.T) {
	t.Parallel()
	txSvc := buildTxService()
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	// prefer ephemeral port to avoid conflicts
	s.addr = "127.0.0.1:0"

	fl := &fakeLifecycle{}
	s.Start(fl)
	if len(fl.hooks) == 0 {
		t.Fatalf("expected hook appended to lifecycle")
	}
	h := fl.hooks[0]
	// call OnStart (starts listener in goroutine) and then OnStop which triggers Shutdown
	if err := h.OnStart(context.Background()); err != nil {
		t.Fatalf("OnStart failed: %v", err)
	}
	if err := h.OnStop(context.Background()); err != nil {
		t.Fatalf("OnStop failed: %v", err)
	}
}

func TestSwaggerServing(t *testing.T) {
	t.Parallel()
	// construct server with nil txSvc (handlers don't require it for swagger)
	s, err := NewFiberServer(zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	// ensure a local ./swagger/index.html exists relative to package working dir
	swaggerDir := "./swagger"
	if err := os.MkdirAll(swaggerDir, 0o755); err != nil {
		t.Fatalf("mkdir swagger: %v", err)
	}
	idxPath := filepath.Join(swaggerDir, "index.html")
	if err := os.WriteFile(idxPath, []byte("<html>ok</html>"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	defer func() {
		_ = os.Remove(idxPath)
		_ = os.Remove(swaggerDir)
	}()

	// request /swagger/ which may redirect from /swagger -> /swagger/.
	req := httptest.NewRequest("GET", "/swagger/", nil)
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("swagger request failed: %v", err)
	}
	// Accept either direct 200 or a redirect from /swagger -> /swagger/
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("expected 200 or redirect for /swagger/ got %d", resp.StatusCode)
	}

	// request a specific swagger file path (index.html)
	req2 := httptest.NewRequest("GET", "/swagger/index.html", nil)
	resp2, err := s.app.Test(req2)
	if err != nil {
		t.Fatalf("swagger index request failed: %v", err)
	}
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /swagger/index.html got %d", resp2.StatusCode)
	}
}

func TestSwaggerRedirect(t *testing.T) {
	t.Parallel()
	s, err := NewFiberServer(zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	req := httptest.NewRequest("GET", "/swagger", nil)
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("swagger redirect request failed: %v", err)
	}
	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("expected redirect for /swagger got %d", resp.StatusCode)
	}
}

func TestCreateTransaction_SaveFails(t *testing.T) {
	t.Parallel()
	repo := &failRepo{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPub{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	body := map[string]string{"to": "0xabc", "value": "1"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := srv.app.Test(req)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 when Save fails, got %d", resp.StatusCode)
	}
}

func TestGetTransaction_NotFound(t *testing.T) {
	t.Parallel()
	repo := &nfRepo{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPub{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	req := httptest.NewRequest("GET", "/v1/transaction/missing", nil)
	resp, _ := srv.app.Test(req)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing tx, got %d", resp.StatusCode)
	}
}
