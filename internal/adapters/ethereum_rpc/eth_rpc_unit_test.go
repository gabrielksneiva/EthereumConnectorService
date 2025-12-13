package ethereum_rpc
package ethereum_rpc

import (
    "encoding/json"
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
        var b strings.Builder
        _, _ = b.ReadFrom(r.Body)
        if strings.Contains(b.String(), "bad") {
            w.WriteHeader(200)
            _, _ = w.Write([]byte("{invalid-json"))
            return
        }

        // otherwise return a successful hex result
        resp := map[string]interface{}{"jsonrpc": "2.0", "result": "0x1", "id": 1}
        _ = json.NewEncoder(w).Encode(resp)
    }))
    defer ts.Close()

    c := New(ts.URL)
    require.NotNil(t, c)

    // Successful call
    b, err := c.rpcCall("eth_blockNumber", nil)
    require.NoError(t, err)
    require.Contains(t, string(b), "0x1")

    // Call that triggers parse error
    _, err = c.rpcCall("bad_method", map[string]string{"arg": "bad"})
    require.Error(t, err)
}
