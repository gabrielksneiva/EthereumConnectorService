package ethereum_rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"
)

func TestEthRPC_ServerResponses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		method, _ := payload["method"].(string)
		resp := map[string]interface{}{"jsonrpc": "2.0", "id": 1}
		switch method {
		case "eth_blockNumber":
			resp["result"] = "0x10"
		case "eth_getBalance":
			resp["result"] = "0x0a"
		case "eth_getTransactionCount":
			resp["result"] = "0x02"
		case "eth_sendRawTransaction":
			resp["result"] = "0xfeed"
		default:
			resp["result"] = nil
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(srv.URL, zap.NewNop())

	if bn, err := client.GetBlockNumber(context.Background()); err != nil || bn != 16 {
		t.Fatalf("GetBlockNumber: err=%v bn=%d", err, bn)
	}
	if bal, err := client.GetBalance(context.Background(), "0x0"); err != nil || bal.String() != "10" {
		t.Fatalf("GetBalance: err=%v bal=%v", err, bal)
	}
	if n, err := client.GetNonce(context.Background(), "0x0"); err != nil || n != 2 {
		t.Fatalf("GetNonce: err=%v n=%d", err, n)
	}
	if h, err := client.SendRawTransactionHex(context.Background(), "", "0x01"); err != nil || h != "0xfeed" {
		t.Fatalf("SendRawTransactionHex: err=%v h=%s", err, h)
	}
}
