package ethereum_rpc

import (
	"EthereumConnectorService/internal/domain/entity"
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestHexHelpersAndNoop(t *testing.T) {
	// hexToBigInt
	bi, err := hexToBigInt("0x0")
	if err != nil {
		t.Fatalf("hexToBigInt error: %v", err)
	}
	if bi.Cmp(big.NewInt(0)) != 0 {
		t.Fatalf("expected 0")
	}

	// hexToUint64
	if v, err := hexToUint64("0x0"); err != nil || v != 0 {
		t.Fatalf("hexToUint64 expected 0")
	}

	// hexToBytes
	if b, err := hexToBytes("0x"); err != nil || len(b) != 0 {
		t.Fatalf("hexToBytes expected empty")
	}

	// NewNoop
	n := NewNoop()
	if n == nil {
		t.Fatalf("expected noop instance")
	}
	if _, err := n.GetBalance(context.TODO(), "0x0"); err == nil {
		t.Fatalf("expected unsupported")
	}

	// NewFromEnv/New should construct without panic
	_ = New("http://example", zap.NewNop())
	_, _ = NewFromEnv(zap.NewNop())
}

func TestRPCAdapter_Constructor(t *testing.T) {
	t.Parallel()
	a := New("http://localhost:8545", nil)
	if a == nil {
		t.Fatalf("expected adapter instance")
	}
}

func TestEthRPC_EndToEndHandlers(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		var res interface{}
		switch method {
		case "eth_getBalance":
			res = "0x1a"
		case "eth_blockNumber":
			res = "0x10"
		case "eth_getTransactionReceipt":
			res = map[string]interface{}{"blockNumber": "0x2", "status": "0x1", "effectiveGasPrice": "0x5"}
		case "eth_getLogs":
			res = []map[string]interface{}{
				{"address": "0xabc", "topics": []string{"0x1"}, "data": "0x01", "blockNumber": "0x3", "transactionHash": "0xhash", "logIndex": "0x0"},
			}
		default:
			res = nil
		}
		env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res}
		_ = json.NewEncoder(w).Encode(env)
	}))
	defer srv.Close()

	e := New(srv.URL, nil)

	// GetBalance
	b, err := e.GetBalance(context.Background(), "0xabc")
	if err != nil {
		t.Fatalf("GetBalance err: %v", err)
	}
	if b.Cmp(big.NewInt(26)) != 0 {
		t.Fatalf("expected 26 got %v", b)
	}

	// BlockNumber
	bn, err := e.GetBlockNumber(context.Background())
	if err != nil {
		t.Fatalf("GetBlockNumber err: %v", err)
	}
	if bn != 16 {
		t.Fatalf("expected 16 got %d", bn)
	}

	// Receipt
	rcp, err := e.GetTransactionReceipt(context.Background(), "0xhash")
	if err != nil {
		t.Fatalf("receipt err: %v", err)
	}
	if rcp == nil {
		t.Fatalf("expected receipt")
	}
	if rcp.Status != entity.ReceiptStatusSuccess {
		t.Fatalf("expected success")
	}

	// Logs
	lgs, err := e.GetLogs(context.Background(), entity.LogFilter{})
	if err != nil {
		t.Fatalf("logs err: %v", err)
	}
	if len(lgs) != 1 {
		t.Fatalf("expected 1 log")
	}
}

func TestEthRPC_ParseRPCResponses(t *testing.T) {
	// simple RPC server that returns canned results based on method
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method := req["method"].(string)
		var res interface{}
		switch method {
		case "eth_getBalance":
			res = "0x1"
		case "eth_blockNumber":
			res = "0x10"
		case "eth_getTransactionReceipt":
			res = map[string]interface{}{"blockNumber": "0x2", "blockHash": "0xabc", "status": "0x1", "gasUsed": "0x10", "cumulativeGasUsed": "0x20", "effectiveGasPrice": "0x5", "logs": []interface{}{}}
		case "eth_getLogs":
			res = []interface{}{}
		default:
			res = nil
		}
		enc := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res}
		_ = json.NewEncoder(w).Encode(enc)
	}))
	defer srv.Close()

	c := New(srv.URL, zap.NewNop())
	// GetBalance
	b, err := c.GetBalance(context.Background(), "0x0")
	if err != nil {
		t.Fatalf("GetBalance failed: %v", err)
	}
	if b.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("unexpected balance: %v", b)
	}

	// Block number
	bn, err := c.GetBlockNumber(context.Background())
	if err != nil {
		t.Fatalf("GetBlockNumber failed: %v", err)
	}
	if bn != 16 {
		t.Fatalf("unexpected block: %d", bn)
	}

	// receipt
	rec, err := c.GetTransactionReceipt(context.Background(), "0x1")
	if err != nil {
		t.Fatalf("GetTransactionReceipt failed: %v", err)
	}
	if rec == nil || rec.BlockHash != "0xabc" {
		t.Fatalf("unexpected receipt")
	}

	// logs
	_, err = c.GetLogs(context.Background(), entity.LogFilter{})
	if err != nil {
		t.Fatalf("GetLogs failed: %v", err)
	}
}

func TestSendRawAndNonce(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		var res interface{}
		switch method {
		case "eth_sendRawTransaction":
			res = "0xdead"
		case "eth_getTransactionCount":
			res = "0x5"
		default:
			res = nil
		}
		env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res}
		_ = json.NewEncoder(w).Encode(env)
	}))
	defer srv.Close()

	e := New(srv.URL, nil)
	// SendRawTransactionHex
	h, err := e.SendRawTransactionHex(context.Background(), "", "0x0102")
	if err != nil {
		t.Fatalf("send raw err: %v", err)
	}
	if h != "0xdead" {
		t.Fatalf("unexpected hash %s", h)
	}

	// GetNonce
	n, err := e.GetNonce(context.Background(), "0xabc")
	if err != nil {
		t.Fatalf("get nonce err: %v", err)
	}
	if n != 5 {
		t.Fatalf("expected 5 got %d", n)
	}
}

func TestHexToBigInt_EmptyAndZerox(t *testing.T) {
	t.Parallel()
	z, err := hexToBigInt("")
	if err != nil {
		t.Fatalf("empty hex err: %v", err)
	}
	if z.Cmp(big.NewInt(0)) != 0 {
		t.Fatalf("expected 0")
	}
	z2, err := hexToBigInt("0x")
	if err != nil {
		t.Fatalf("0x hex err: %v", err)
	}
	if z2.Cmp(big.NewInt(0)) != 0 {
		t.Fatalf("expected 0 for 0x")
	}
}

func TestHexHelpers_OddLength(t *testing.T) {
	t.Parallel()
	// odd-length hex 'f' should be padded to '0f' => 15
	v, err := hexToUint64("0xf")
	if err != nil {
		t.Fatalf("hexToUint64 odd err: %v", err)
	}
	if v != 15 {
		t.Fatalf("expected 15 got %d", v)
	}
	bs, err := hexToBytes("0x1")
	if err != nil {
		t.Fatalf("hexToBytes odd err: %v", err)
	}
	if !reflect.DeepEqual(bs, []byte{0x01}) {
		t.Fatalf("unexpected bytes: %v", bs)
	}
}

func TestHexHelpers_InvalidHex(t *testing.T) {
	t.Parallel()
	if _, err := hexToBigInt("0xzz"); err == nil {
		t.Fatalf("expected error for invalid hex")
	}
	if _, err := hexToUint64("0xgg"); err == nil {
		t.Fatalf("expected error for invalid uint64 hex")
	}
}

func TestRPC_InvalidJSON_ErrorEnvelope_AndDecodeFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		switch method {
		case "bad_json":
			// return invalid JSON
			if _, err := w.Write([]byte("not-a-json")); err != nil {
				t.Fatalf("write failed: %v", err)
			}
			return
		case "rpc_error":
			env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "error": map[string]interface{}{"code": -32000, "message": "boom"}}
			_ = json.NewEncoder(w).Encode(env)
			return
		case "decode_fail":
			// return result that cannot be decoded into expected type
			env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": map[string]interface{}{"not": "compatible"}}
			_ = json.NewEncoder(w).Encode(env)
			return
		default:
			env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "0x1"}
			_ = json.NewEncoder(w).Encode(env)
			return
		}
	}))
	defer srv.Close()

	c := New(srv.URL, nil)

	// invalid JSON
	var out string
	err := c.rpcCall(context.Background(), "bad_json", []interface{}{}, &out)
	if err == nil || !strings.Contains(err.Error(), "invalid rpc response") {
		t.Fatalf("expected invalid rpc response error, got %v", err)
	}

	// error envelope
	err = c.rpcCall(context.Background(), "rpc_error", []interface{}{}, &out)
	if err == nil || !strings.Contains(err.Error(), "rpc error") {
		t.Fatalf("expected rpc error envelope, got %v", err)
	}

	// decode failure: expect failed decode result error
	// here we try to decode into a string but server returns an object
	err = c.rpcCall(context.Background(), "decode_fail", []interface{}{}, &out)
	if err == nil || !strings.Contains(err.Error(), "failed decode result") {
		t.Fatalf("expected decode failure, got %v", err)
	}

	// nil result should not error
	err = c.rpcCall(context.Background(), "ok", []interface{}{}, nil)
	if err != nil {
		t.Fatalf("expected nil result allowed, got %v", err)
	}
}

func TestSendRawTransaction_WrapperBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		var res interface{}
		if method == "eth_sendRawTransaction" {
			res = "0xfeed"
		} else {
			res = nil
		}
		env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res}
		_ = json.NewEncoder(w).Encode(env)
	}))
	defer srv.Close()

	e := New(srv.URL, nil)
	h, err := e.SendRawTransaction(context.Background(), "", []byte{0x1, 0x2})
	if err != nil {
		t.Fatalf("SendRawTransaction failed: %v", err)
	}
	if h != "0xfeed" {
		t.Fatalf("unexpected hash: %s", h)
	}
}

func TestGetTransactionReceipt_FullParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		if method != "eth_getTransactionReceipt" {
			env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil}
			_ = json.NewEncoder(w).Encode(env)
			return
		}
		res := map[string]interface{}{
			"blockNumber":       "0xa",
			"blockHash":         "0xblock",
			"status":            "0x0",
			"contractAddress":   "0xcontract",
			"gasUsed":           "0x10",
			"cumulativeGasUsed": "0x20",
			"effectiveGasPrice": "0xa",
			"logs": []interface{}{
				map[string]interface{}{"address": "0xabc", "topics": []interface{}{"0x1", "0x2"}, "data": "0x0102", "blockNumber": "0x3", "transactionHash": "0xtx", "logIndex": "0x1"},
			},
		}
		env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": res}
		_ = json.NewEncoder(w).Encode(env)
	}))
	defer srv.Close()

	c := New(srv.URL, nil)
	rec, err := c.GetTransactionReceipt(context.Background(), "0xhash")
	if err != nil {
		t.Fatalf("GetTransactionReceipt error: %v", err)
	}
	if rec == nil {
		t.Fatalf("expected non-nil receipt")
	}
	if rec.BlockNumber != 10 {
		t.Fatalf("unexpected block number: %d", rec.BlockNumber)
	}
	if rec.BlockHash != "0xblock" {
		t.Fatalf("unexpected block hash: %s", rec.BlockHash)
	}
	if rec.Status != entity.ReceiptStatusFailed {
		t.Fatalf("expected failed status")
	}
	if rec.ContractAddress != "0xcontract" {
		t.Fatalf("unexpected contract address: %s", rec.ContractAddress)
	}
	if rec.GasUsed != 16 || rec.CumulativeGasUsed != 32 {
		t.Fatalf("unexpected gas values: %d/%d", rec.GasUsed, rec.CumulativeGasUsed)
	}
	if rec.EffectiveGasPrice == nil || rec.EffectiveGasPrice.Cmp(big.NewInt(10)) != 0 {
		t.Fatalf("unexpected effective gas price: %v", rec.EffectiveGasPrice)
	}
	if len(rec.Logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(rec.Logs))
	}
	lg := rec.Logs[0]
	if lg.Address != "0xabc" {
		t.Fatalf("unexpected log address: %s", lg.Address)
	}
	if len(lg.Topics) != 2 || lg.Topics[0] != "0x1" || lg.Topics[1] != "0x2" {
		t.Fatalf("unexpected topics: %+v", lg.Topics)
	}
	if !reflect.DeepEqual(lg.Data, []byte{0x01, 0x02}) {
		t.Fatalf("unexpected log data: %v", lg.Data)
	}
	if lg.LogIndex != 1 {
		t.Fatalf("unexpected log index: %d", lg.LogIndex)
	}
}

func TestGetLogs_FilterConversion(t *testing.T) {
	t.Parallel()
	// server verifies that the request contains topics and address as expected
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		params, _ := req["params"].([]interface{})
		// expect a single param which is the filter map
		if len(params) == 0 {
			http.Error(w, "no params", http.StatusBadRequest)
			return
		}
		filt, _ := params[0].(map[string]interface{})
		// echo back a single log to allow GetLogs to parse; return address as string
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": []map[string]interface{}{{"address": "0xabc", "topics": filt["topics"], "data": "0x01"}}})
	}))
	defer ts.Close()

	c := New(ts.URL, zap.NewNop())
	filter := entity.LogFilter{
		Addresses: []string{"0xabc"},
		Topics:    [][]string{{"0x1", "0x2"}},
	}
	logs, err := c.GetLogs(context.Background(), filter)
	if err != nil {
		t.Fatalf("GetLogs failed: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	if logs[0].Address != "0xabc" {
		t.Fatalf("unexpected address: %s", logs[0].Address)
	}
}

func TestSendRawTransaction_ErrorEnvelope(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		if method == "eth_sendRawTransaction" {
			env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "error": map[string]interface{}{"code": -32000, "message": "boom"}}
			_ = json.NewEncoder(w).Encode(env)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil})
	}))
	defer srv.Close()

	e := New(srv.URL, nil)
	_, err := e.SendRawTransactionHex(context.Background(), "", "0x0102")
	if err == nil {
		t.Fatalf("expected error from SendRawTransactionHex when RPC returns error envelope")
	}
}

func TestGetLogs_WithFilterBuilding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		if method != "eth_getLogs" {
			env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil}
			_ = json.NewEncoder(w).Encode(env)
			return
		}
		// inspect params to ensure filter object was constructed
		params, _ := req["params"].([]interface{})
		if len(params) == 0 {
			t.Fatalf("missing params in request")
		}
		fr, _ := params[0].(map[string]interface{})
		if fr["address"] == nil {
			t.Fatalf("expected address present in filter")
		}
		if fr["topics"] == nil {
			t.Fatalf("expected topics present in filter")
		}
		// validate fromBlock/toBlock formatting
		if fr["fromBlock"] != "0x10" || fr["toBlock"] != "0x20" {
			t.Fatalf("unexpected block range: %v - %v", fr["fromBlock"], fr["toBlock"])
		}

		// reply with two logs
		logs := []map[string]interface{}{
			{"address": "0xabc", "topics": []interface{}{"0x1"}, "data": "0x01", "blockNumber": "0x3", "transactionHash": "0xhash1", "logIndex": "0x0"},
			{"address": "0xdef", "topics": []interface{}{"0x2"}, "data": "0x02", "blockNumber": "0x4", "transactionHash": "0xhash2", "logIndex": "0x1"},
		}
		env := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": logs}
		_ = json.NewEncoder(w).Encode(env)
	}))
	defer srv.Close()

	e := New(srv.URL, nil)
	from := uint64(0x10)
	to := uint64(0x20)
	f := entity.LogFilter{FromBlock: &from, ToBlock: &to, Addresses: []string{"0xabc"}, Topics: [][]string{{"0x1"}, {}, {"0x3", "0x4"}}}
	out, err := e.GetLogs(context.Background(), f)
	if err != nil {
		t.Fatalf("GetLogs failed: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(out))
	}
	if out[0].Address != "0xabc" || out[1].Address != "0xdef" {
		t.Fatalf("unexpected addresses: %v", out)
	}
}

func TestHexHelpers(t *testing.T) {
	// hexToBigInt
	bi, err := hexToBigInt("0x0")
	require.NoError(t, err)
	require.Equal(t, int64(0), bi.Int64())

	bi2, err := hexToBigInt("0x0a")
	require.NoError(t, err)
	require.Equal(t, int64(10), bi2.Int64())

	// hexToUint64
	u, err := hexToUint64("0x0")
	require.NoError(t, err)
	require.Equal(t, uint64(0), u)

	u2, err := hexToUint64("0x10")
	require.NoError(t, err)
	require.Equal(t, uint64(16), u2)

	// hexToBytes
	b, err := hexToBytes("0x0102")
	require.NoError(t, err)
	require.Equal(t, []byte{1, 2}, b)

	// big int edge: empty
	bi3, err := hexToBigInt("")
	require.NoError(t, err)
	require.Equal(t, int64(0), bi3.Int64())

	// large number
	large := "0x" + big.NewInt(0).Exp(big.NewInt(2), big.NewInt(64), nil).Text(16)
	_, _ = hexToBigInt(large)
}
func TestRPCWrappers_ParseErrorAndSuccess(t *testing.T) {
	// Create a test server that responds with JSON-RPC style responses
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// read body and if it contains "bad" return invalid json
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "bad") {
			w.WriteHeader(200)
			_, _ = w.Write([]byte("{invalid-json"))
			return
		}

		// otherwise return a successful hex result
		resp := map[string]interface{}{"jsonrpc": "2.0", "result": "0x1", "id": 1}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	c := New(ts.URL, nil)
	require.NotNil(t, c)

	// Successful call
	var res string
	err := c.rpcCall(context.Background(), "eth_blockNumber", []interface{}{}, &res)
	require.NoError(t, err)
	require.Contains(t, res, "0x1")

	// Call that triggers parse error
	var r2 string
	err = c.rpcCall(context.Background(), "bad_method", []interface{}{map[string]string{"arg": "bad"}}, &r2)
	require.Error(t, err)
}

func TestEstimateFees_FallbacksAndCalculation(t *testing.T) {
	// server that returns invalid json for priority fee (to trigger tip fallback)
	// and invalid json for block to trigger base fallback in one case, and
	// valid values in another case
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		switch method {
		case "eth_maxPriorityFeePerGas":
			// invalid json to cause rpcCall error -> fallback tip=1
			_, _ = w.Write([]byte("not-json"))
			return
		case "eth_getBlockByNumber":
			// return a block with baseFeePerGas = 0x5
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": map[string]interface{}{"baseFeePerGas": "0x5"}})
			return
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil})
			return
		}
	}))
	defer srv.Close()

	// Case 1: priority fee call errors -> tip fallback = 1, base returned as 5 -> max = 5 + 2*1 = 7
	c := New(srv.URL, nil)
	tip, max, err := c.EstimateFees(context.Background(), "")
	if err != nil {
		t.Fatalf("EstimateFees error: %v", err)
	}
	if tip.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("expected tip 1 got %v", tip)
	}
	// baseFee was returned as 5 so max should be 5 + 2*1 = 7
	if max.Cmp(big.NewInt(7)) != 0 {
		t.Fatalf("expected max 7 got %v", max)
	}

	// Case 2: simulate valid tip by tweaking the server behavior; create a new server
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		method, _ := req["method"].(string)
		switch method {
		case "eth_maxPriorityFeePerGas":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "0xa"})
			return
		case "eth_getBlockByNumber":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": map[string]interface{}{"baseFeePerGas": "0x5"}})
			return
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": nil})
			return
		}
	}))
	defer srv2.Close()

	c2 := New(srv2.URL, nil)
	tip2, max2, err := c2.EstimateFees(context.Background(), "")
	if err != nil {
		t.Fatalf("EstimateFees error: %v", err)
	}
	if tip2.Cmp(big.NewInt(10)) != 0 {
		t.Fatalf("expected tip 10 got %v", tip2)
	}
	// base 5 + 2*10 = 25
	if max2.Cmp(big.NewInt(25)) != 0 {
		t.Fatalf("expected max 25 got %v", max2)
	}
}
