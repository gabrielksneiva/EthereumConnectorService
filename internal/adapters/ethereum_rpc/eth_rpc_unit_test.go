package ethereum_rpc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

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
