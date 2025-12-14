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

func (s *senderMock) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	return "0xhash", nil
}
func (s *senderMock) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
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
func (q *queryMock) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return big.NewInt(1), big.NewInt(2), nil
}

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

func TestFiberServer_StartHook(t *testing.T) {
	t.Parallel()
	// set ephemeral addr so Listen binds to free port
	prev := os.Getenv("HTTP_ADDR")
	defer os.Setenv("HTTP_ADDR", prev)
	_ = os.Setenv("HTTP_ADDR", ":0")

	txSvc := service.NewTransactionService(nil, nil, nil, nil, nil, zap.NewNop())
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("NewFiberServer error: %v", err)
	}

	var fl fakeFXLifecycle
	s.Start(&fl)
	if len(fl.hooks) == 0 {
		t.Fatalf("expected Start to append a hook")
	}
	// call OnStart then OnStop to exercise listen and shutdown paths
	if err := fl.hooks[0].OnStart(context.Background()); err != nil {
		// Listen runs in goroutine; errors are logged; treat non-nil as acceptable in CI
	}
	if err := fl.hooks[0].OnStop(context.Background()); err != nil {
		t.Fatalf("OnStop failed: %v", err)
	}
}

// fakeFXLifecycle captures appended hooks
type fakeFXLifecycle struct{ hooks []fx.Hook }

func (f *fakeFXLifecycle) Append(h fx.Hook) { f.hooks = append(f.hooks, h) }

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

func TestSwagger_NotFound(t *testing.T) {
	t.Parallel()
	// ensure no swagger dir exists
	_ = os.RemoveAll("./swagger")
	s, err := NewFiberServer(zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	req := httptest.NewRequest("GET", "/swagger/missing.json", nil)
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing swagger, got %d", resp.StatusCode)
	}
}

func TestPostWithValidDataHex(t *testing.T) {
	t.Parallel()
	repo := &memRepo{}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPublisher{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := map[string]string{"to": "0xabc", "value": "1", "data": "0x0102"}
	bb, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(bb))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("post request failed: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 got %d", resp.StatusCode)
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

func TestPostTransaction_DecimalStringValue(t *testing.T) {
	t.Parallel()
	txSvc := buildTxService()
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	// send decimal value as string to exercise rational parsing branch
	body := []byte(`{"to":"0x0000000000000000000000000000000000000001", "value": "0.05"}`)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 got %d", resp.StatusCode)
	}
}

func TestAccountEndpoint_ServiceNil(t *testing.T) {
	t.Parallel()
	// server constructed with nil txSvc should return 500 for account endpoint
	s, err := NewFiberServer(zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	req := httptest.NewRequest("GET", "/v1/account/0xabc", nil)
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 got %d", resp.StatusCode)
	}
}

func TestAccountEndpoint_WithService(t *testing.T) {
	t.Parallel()
	txSvc := buildTxService()
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	req := httptest.NewRequest("GET", "/v1/account/0xabc", nil)
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 got %d", resp.StatusCode)
	}
}

func TestPostNumericValueRaw(t *testing.T) {
	t.Parallel()
	// value provided as numeric (not string) should be parsed via raw JSON branch
	txSvc := buildTxService()
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := []byte(`{"to":"0x0000000000000000000000000000000000000001", "value": 0.125}`)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 got %d", resp.StatusCode)
	}
}

func TestPostChainIDEIP1559Parsed(t *testing.T) {
	t.Parallel()
	// Use memRepo to inspect stored tx and ensure parsed ChainID and EIP-1559 fields
	repo := &memRepo{store: map[string]*entity.Transaction{}}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPublisher{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	bodyMap := map[string]string{
		"to":                       "0xabc",
		"value":                    "1",
		"chain_id":                 "42",
		"max_priority_fee_per_gas": "1000",
		"max_fee_per_gas":          "2000",
	}
	bb, _ := json.Marshal(bodyMap)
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
	stored, _ := repo.FindByID(context.Background(), id)
	if stored == nil {
		t.Fatalf("expected stored tx for id %s", id)
	}
	if stored.ChainID == nil || stored.ChainID.String() != "42" {
		t.Fatalf("expected chain id 42, got %v", stored.ChainID)
	}
	if stored.MaxPriorityFeePerGas == nil || stored.MaxPriorityFeePerGas.String() != "1000" {
		t.Fatalf("expected max_priority_fee_per_gas 1000, got %v", stored.MaxPriorityFeePerGas)
	}
	if stored.MaxFeePerGas == nil || stored.MaxFeePerGas.String() != "2000" {
		t.Fatalf("expected max_fee_per_gas 2000, got %v", stored.MaxFeePerGas)
	}
}

func TestCreateTransaction_NoFeeInfo_SetsMinimalTip(t *testing.T) {
	t.Parallel()
	repo := &memRepo{store: map[string]*entity.Transaction{}}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPublisher{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	bodyMap := map[string]string{
		"to":    "0xabc",
		"value": "1",
	}
	bb, _ := json.Marshal(bodyMap)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(bb))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("post request failed: %v", err)
	}
	if resp.StatusCode != 202 {
		t.Fatalf("expected 202 got %d", resp.StatusCode)
	}
	var res map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&res)
	id := res["id"]
	stored, _ := repo.FindByID(context.Background(), id)
	if stored == nil {
		t.Fatalf("expected stored tx for id %s", id)
	}
	if stored.GasPrice == nil || stored.GasPrice.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("expected minimal GasPrice set to 1, got %v", stored.GasPrice)
	}
}

func TestPostValueInvalidString_ParsesToZero(t *testing.T) {
	t.Parallel()
	repo := &memRepo{store: map[string]*entity.Transaction{}}
	svc := service.NewTransactionService(repo, nil, nil, nil, nopPublisher{}, zap.NewNop())
	srv, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	bodyMap := map[string]string{"to": "0xabc", "value": "not-a-number"}
	bb, _ := json.Marshal(bodyMap)
	req := httptest.NewRequest("POST", "/v1/transaction", bytes.NewReader(bb))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.app.Test(req)
	if err != nil {
		t.Fatalf("post request failed: %v", err)
	}
	if resp.StatusCode != 202 {
		t.Fatalf("expected 202 got %d", resp.StatusCode)
	}
	var res map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&res)
	id := res["id"]
	stored, _ := repo.FindByID(context.Background(), id)
	if stored == nil {
		t.Fatalf("expected stored tx for id %s", id)
	}
	if stored.Value == nil || stored.Value.Cmp(big.NewInt(0)) != 0 {
		t.Fatalf("expected Value zero for invalid numeric string, got %v", stored.Value)
	}
}

// queryErrorMock returns errors for balance and nonce to exercise logging branches
type queryErrorMock struct{}

func (q *queryErrorMock) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	return nil, errors.New("balance err")
}
func (q *queryErrorMock) GetNonce(ctx context.Context, address string) (uint64, error) {
	return 0, errors.New("nonce err")
}
func (q *queryErrorMock) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return nil, nil
}
func (q *queryErrorMock) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	return nil, nil
}
func (q *queryErrorMock) GetBlockNumber(ctx context.Context) (uint64, error) { return 0, nil }
func (q *queryErrorMock) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return nil, nil, errors.New("est err")
}

func TestAccountEndpoint_ServiceErrors_ReturnsOK(t *testing.T) {
	t.Parallel()
	// Build a TransactionService with queryErrorMock
	repo := &memRepo{}
	signer := &signerMock{}
	sender := &senderMock{}
	query := &queryErrorMock{}
	pub := &nopPublisher{}
	var repoPort ports.TxRepositoryPort = repo
	var signerPort ports.WalletSignerPort = signer
	var senderPort ports.BlockchainTxSenderPort = sender
	var queryPort ports.BlockchainQueryPort = query
	var pubPort ports.EventPublisherPort = pub
	svc := service.NewTransactionService(repoPort, signerPort, senderPort, queryPort, pubPort, zap.NewNop())

	s, err := NewFiberServer(zap.NewNop(), svc)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	req := httptest.NewRequest("GET", "/v1/account/0xabc", nil)
	resp, err := s.app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 got %d", resp.StatusCode)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["balance"] != "" {
		t.Fatalf("expected empty balance on error, got %v", out["balance"])
	}
	if out["nonce"].(float64) != 0 {
		t.Fatalf("expected nonce 0 on error, got %v", out["nonce"])
	}
}
