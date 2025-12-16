package ethereum_rpc

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"EthereumConnectorService/internal/domain/entity"

	"go.uber.org/zap"
)

func TestChainRouter_RoutesByChain(t *testing.T) {
	t.Parallel()

	// server A returns tx hash feedA and nonce 1
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		var res interface{}
		switch method {
		case "eth_sendRawTransaction":
			res = "0xa"
		case "eth_getTransactionCount":
			res = "0x1"
		default:
			res = nil
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res})
	}))
	defer srvA.Close()

	// server B returns tx hash feedB and nonce 2
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		var res interface{}
		switch method {
		case "eth_sendRawTransaction":
			res = "0xb"
		case "eth_getTransactionCount":
			res = "0x2"
		default:
			res = nil
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res})
	}))
	defer srvB.Close()

	mapping := map[string]string{"A": srvA.URL, "B": srvB.URL}
	cr, err := NewChainRouter(mapping, zap.NewNop())
	if err != nil {
		t.Fatalf("NewChainRouter error: %v", err)
	}

	// send on chain A
	hA, err := cr.SendRawTransaction(context.Background(), "A", []byte{0x1})
	if err != nil {
		t.Fatalf("SendRawTransaction A error: %v", err)
	}
	if hA != "0xa" {
		t.Fatalf("unexpected hash for A: %s", hA)
	}

	// send on chain B
	hB, err := cr.SendRawTransaction(context.Background(), "B", []byte{0x1})
	if err != nil {
		t.Fatalf("SendRawTransaction B error: %v", err)
	}
	if hB != "0xb" {
		t.Fatalf("unexpected hash for B: %s", hB)
	}

	// unknown chain should return unsupported
	if _, err := cr.SendRawTransaction(context.Background(), "X", []byte{0x1}); err == nil {
		t.Fatalf("expected error for unknown chain")
	}

	// nonce routing
	nA, err := cr.GetNonce(context.Background(), "0xabc")
	if err != nil {
		t.Fatalf("GetNonce default failed: %v", err)
	}
	if nA != 1 && nA != 2 {
		// Accept either default client depending on iteration; just ensure call succeeds
		t.Fatalf("unexpected nonce: %d", nA)
	}

	// Also exercise other router methods (use default client behavior)
	if _, err := cr.SendRawTransactionHex(context.Background(), "A", "0x0102"); err != nil {
		t.Fatalf("SendRawTransactionHex failed: %v", err)
	}
	// GetBalance should not error (servers return nil for balance by default)
	if _, err := cr.GetBalance(context.Background(), "0x0"); err != nil {
		t.Fatalf("GetBalance failed: %v", err)
	}
	if _, err := cr.GetTransactionReceipt(context.Background(), "0xtx"); err != nil {
		t.Fatalf("GetTransactionReceipt failed: %v", err)
	}
	if _, err := cr.GetLogs(context.Background(), entity.LogFilter{}); err != nil {
		t.Fatalf("GetLogs failed: %v", err)
	}
	if _, err := cr.GetBlockNumber(context.Background()); err != nil {
		t.Fatalf("GetBlockNumber failed: %v", err)
	}
}

func TestChainRouter_EstimateFeesRouting(t *testing.T) {
	t.Parallel()
	// server A returns tip=0x2 base=0x3 => max = 3 + 2*2 = 7
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		switch method {
		case "eth_maxPriorityFeePerGas":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "0x2"})
			return
		case "eth_getBlockByNumber":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": map[string]interface{}{"baseFeePerGas": "0x3"}})
			return
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil})
			return
		}
	}))
	defer srvA.Close()

	// server B returns tip=0x1 base=0x1 => max = 1 + 2*1 = 3
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		switch method {
		case "eth_maxPriorityFeePerGas":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "0x1"})
			return
		case "eth_getBlockByNumber":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": map[string]interface{}{"baseFeePerGas": "0x1"}})
			return
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil})
			return
		}
	}))
	defer srvB.Close()

	mapping := map[string]string{"A": srvA.URL, "B": srvB.URL}
	cr, err := NewChainRouter(mapping, zap.NewNop())
	if err != nil {
		t.Fatalf("NewChainRouter error: %v", err)
	}

	tipA, maxA, err := cr.EstimateFees(context.Background(), "A")
	if err != nil {
		t.Fatalf("EstimateFees A error: %v", err)
	}
	if tipA.Cmp(big.NewInt(2)) != 0 {
		t.Fatalf("unexpected tip A: %v", tipA)
	}
	if maxA.Cmp(big.NewInt(7)) != 0 {
		t.Fatalf("unexpected max A: %v", maxA)
	}

	tipB, maxB, err := cr.EstimateFees(context.Background(), "B")
	if err != nil {
		t.Fatalf("EstimateFees B error: %v", err)
	}
	if tipB.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("unexpected tip B: %v", tipB)
	}
	if maxB.Cmp(big.NewInt(3)) != 0 {
		t.Fatalf("unexpected max B: %v", maxB)
	}

	// unknown chain should return unsupported
	if _, _, err := cr.EstimateFees(context.Background(), "X"); err == nil {
		t.Fatalf("expected unsupported for unknown chain")
	}
}

func TestNewChainRouter_EmptyMapping(t *testing.T) {
	t.Parallel()
	if _, err := NewChainRouter(map[string]string{}, zap.NewNop()); err == nil {
		t.Fatalf("expected error for empty mapping")
	}
}

func TestChainRouter_ErrorPaths(t *testing.T) {
	t.Parallel()
	// construct router with no clients to force errors
	cr := &ChainRouter{clients: map[string]*EvmRPC{}, defaultKey: "", logger: zap.NewNop()}

	if _, err := cr.SendRawTransaction(context.Background(), "A", []byte{0x1}); err == nil {
		t.Fatalf("expected error for SendRawTransaction with unknown chain")
	}
	if _, err := cr.SendRawTransactionHex(context.Background(), "A", "0x01"); err == nil {
		t.Fatalf("expected error for SendRawTransactionHex with unknown chain")
	}
	if _, err := cr.GetBalance(context.Background(), "0x0"); err == nil {
		t.Fatalf("expected error for GetBalance when no default client")
	}
	if _, err := cr.GetNonce(context.Background(), "0x0"); err == nil {
		t.Fatalf("expected error for GetNonce when no default client")
	}
	if _, err := cr.GetTransactionReceipt(context.Background(), "0xtx"); err == nil {
		t.Fatalf("expected error for GetTransactionReceipt when no default client")
	}
	if _, err := cr.GetLogs(context.Background(), entity.LogFilter{}); err == nil {
		t.Fatalf("expected error for GetLogs when no default client")
	}
	if _, err := cr.GetBlockNumber(context.Background()); err == nil {
		t.Fatalf("expected error for GetBlockNumber when no default client")
	}
}
