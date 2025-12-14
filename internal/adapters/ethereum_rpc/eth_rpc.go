package ethereum_rpc

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"

	"go.uber.org/zap"
)

type EthRPC struct {
	endpoint   string
	httpClient *http.Client
	logger     *zap.Logger
}

// NoopEth is a fallback implementation that returns ErrUnsupported for all operations.
type NoopEth struct{}

func NewNoop() *NoopEth { return &NoopEth{} }

func (n *NoopEth) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	return "", ports.ErrUnsupported
}

func (n *NoopEth) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
	return "", ports.ErrUnsupported
}

func (n *NoopEth) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	return nil, ports.ErrUnsupported
}

func (n *NoopEth) GetNonce(ctx context.Context, address string) (uint64, error) {
	return 0, ports.ErrUnsupported
}

func (n *NoopEth) GetBlockNumber(ctx context.Context) (uint64, error) {
	return 0, ports.ErrUnsupported
}

func (n *NoopEth) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	return nil, ports.ErrUnsupported
}

func (n *NoopEth) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	return nil, ports.ErrUnsupported
}

// EstimateFees returns unsupported for the noop implementation.
func (n *NoopEth) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	return nil, nil, ports.ErrUnsupported
}

// EstimateFees queries the node for a suggested priority fee and computes a conservative
// max fee (baseFee + 2*tip). Returns tip and maxFee in wei.
func (e *EthRPC) EstimateFees(ctx context.Context, chain string) (*big.Int, *big.Int, error) {
	// get suggested priority fee
	var tipHex string
	if err := e.rpcCall(ctx, "eth_maxPriorityFeePerGas", []interface{}{}, &tipHex); err != nil {
		// do not fail hard; fall back to 1 wei tip
		tipHex = "0x1"
	}
	tip, err := hexToBigInt(tipHex)
	if err != nil {
		tip = big.NewInt(1)
	}

	// get latest block to read baseFeePerGas
	var block map[string]interface{}
	if err := e.rpcCall(ctx, "eth_getBlockByNumber", []interface{}{"latest", false}, &block); err != nil {
		// fallback: assume zero base fee
		base := big.NewInt(0)
		max := new(big.Int).Add(base, new(big.Int).Mul(tip, big.NewInt(2)))
		return tip, max, nil
	}
	var baseFee *big.Int
	if v, ok := block["baseFeePerGas"].(string); ok {
		bf, berr := hexToBigInt(v)
		if berr != nil {
			baseFee = big.NewInt(0)
		} else {
			baseFee = bf
		}
	} else {
		baseFee = big.NewInt(0)
	}
	// maxFee = baseFee + 2*tip
	maxFee := new(big.Int).Add(baseFee, new(big.Int).Mul(tip, big.NewInt(2)))
	return tip, maxFee, nil
}

func NewFromEnv(logger *zap.Logger) (*EthRPC, error) {
	// Prefer explicit ETH_RPC_URL env var, otherwise fall back to a sensible default.
	if u := os.Getenv("ETH_RPC_URL"); u != "" {
		return New(u, logger), nil
	}
	// legacy/default: public sepolia endpoint
	url := "https://ethereum-sepolia-rpc.publicnode.com"
	return New(url, logger), nil
}

func New(endpoint string, logger *zap.Logger) *EthRPC {
	return &EthRPC{
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}
}

// --- low-level JSON-RPC call ---
func (e *EthRPC) rpcCall(ctx context.Context, method string, params interface{}, result interface{}) error {
	reqBody := map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
	b, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, "POST", e.endpoint, strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			if e.logger != nil {
				e.logger.Warn("failed closing response body", zap.Error(cerr))
			}
		}
	}()
	body, _ := io.ReadAll(resp.Body)

	var envelope struct {
		Jsonrpc string          `json:"jsonrpc"`
		ID      interface{}     `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("invalid rpc response: %w; body=%s", err, string(body))
	}
	if envelope.Error != nil {
		return fmt.Errorf("rpc error: %d %s", envelope.Error.Code, envelope.Error.Message)
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(envelope.Result, result); err != nil {
		return fmt.Errorf("failed decode result: %w; raw=%s", err, string(envelope.Result))
	}
	return nil
}

// --- helper parsers ---
func hexToBigInt(hexs string) (*big.Int, error) {
	if hexs == "" || hexs == "0x" {
		return big.NewInt(0), nil
	}
	s := strings.TrimPrefix(hexs, "0x")
	// If hex string has odd length, pad with a leading 0 so DecodeString accepts it.
	if len(s)%2 == 1 {
		s = "0" + s
	}
	i := new(big.Int)
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, err
	}
	i.SetBytes(b)
	return i, nil
}

func hexToUint64(hexs string) (uint64, error) {
	if hexs == "" || hexs == "0x" {
		return 0, nil
	}
	s := strings.TrimPrefix(hexs, "0x")
	if len(s)%2 == 1 {
		s = "0" + s
	}
	v := new(big.Int)
	b, err := hex.DecodeString(s)
	if err != nil {
		return 0, err
	}
	v.SetBytes(b)
	return v.Uint64(), nil
}

func hexToBytes(hexs string) ([]byte, error) {
	s := strings.TrimPrefix(hexs, "0x")
	if s == "" {
		return []byte{}, nil
	}
	if len(s)%2 == 1 {
		s = "0" + s
	}
	return hex.DecodeString(s)
}

// --- Implementation of ports ---
func (e *EthRPC) SendRawTransaction(ctx context.Context, chain string, signedTx []byte) (string, error) {
	hexTx := "0x" + hex.EncodeToString(signedTx)
	return e.SendRawTransactionHex(ctx, "", hexTx)
}

func (e *EthRPC) SendRawTransactionHex(ctx context.Context, chain string, signedTxHex string) (string, error) {
	var res string
	if err := e.rpcCall(ctx, "eth_sendRawTransaction", []interface{}{signedTxHex}, &res); err != nil {
		return "", err
	}
	return res, nil
}

func (e *EthRPC) GetBalance(ctx context.Context, address string) (*big.Int, error) {
	var res string
	if err := e.rpcCall(ctx, "eth_getBalance", []interface{}{address, "latest"}, &res); err != nil {
		return nil, err
	}
	return hexToBigInt(res)
}

func (e *EthRPC) GetNonce(ctx context.Context, address string) (uint64, error) {
	var res string
	if err := e.rpcCall(ctx, "eth_getTransactionCount", []interface{}{address, "pending"}, &res); err != nil {
		return 0, err
	}
	return hexToUint64(res)
}

func (e *EthRPC) GetBlockNumber(ctx context.Context) (uint64, error) {
	var res string
	if err := e.rpcCall(ctx, "eth_blockNumber", []interface{}{}, &res); err != nil {
		return 0, err
	}
	return hexToUint64(res)
}

func (e *EthRPC) GetTransactionReceipt(ctx context.Context, txHash string) (*entity.Receipt, error) {
	var raw map[string]interface{}
	if err := e.rpcCall(ctx, "eth_getTransactionReceipt", []interface{}{txHash}, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, nil
	}
	r := &entity.Receipt{TxHash: txHash}
	if v, ok := raw["blockNumber"].(string); ok {
		bn, _ := hexToUint64(v)
		r.BlockNumber = bn
	}
	if v, ok := raw["blockHash"].(string); ok {
		r.BlockHash = v
	}
	if v, ok := raw["status"].(string); ok {
		st, _ := hexToUint64(v)
		if st == 1 {
			r.Status = entity.ReceiptStatusSuccess
		} else {
			r.Status = entity.ReceiptStatusFailed
		}
	}
	if v, ok := raw["contractAddress"].(string); ok {
		r.ContractAddress = v
	}
	if v, ok := raw["gasUsed"].(string); ok {
		gu, _ := hexToUint64(v)
		r.GasUsed = gu
	}
	if v, ok := raw["cumulativeGasUsed"].(string); ok {
		cgu, _ := hexToUint64(v)
		r.CumulativeGasUsed = cgu
	}
	if v, ok := raw["effectiveGasPrice"].(string); ok {
		egp, _ := hexToBigInt(v)
		r.EffectiveGasPrice = egp
	}
	// logs
	if logsRaw, ok := raw["logs"].([]interface{}); ok {
		logs := make([]entity.Log, 0, len(logsRaw))
		for _, lr := range logsRaw {
			m, ok := lr.(map[string]interface{})
			if !ok {
				continue
			}
			var lg entity.Log
			if addr, ok := m["address"].(string); ok {
				lg.Address = addr
			}
			if topics, ok := m["topics"].([]interface{}); ok {
				for _, t := range topics {
					if ts, ok := t.(string); ok {
						lg.Topics = append(lg.Topics, ts)
					}
				}
			}
			if data, ok := m["data"].(string); ok {
				b, _ := hexToBytes(data)
				lg.Data = b
			}
			if bn, ok := m["blockNumber"].(string); ok {
				n, _ := hexToUint64(bn)
				lg.BlockNumber = n
			}
			if txh, ok := m["transactionHash"].(string); ok {
				lg.TxHash = txh
			}
			if li, ok := m["logIndex"].(string); ok {
				ix, _ := hexToUint64(li)
				lg.LogIndex = uint32(ix)
			}
			logs = append(logs, lg)
		}
		r.Logs = logs
	}
	return r, nil
}

func (e *EthRPC) GetLogs(ctx context.Context, f entity.LogFilter) ([]entity.Log, error) {
	// build filter object compatible with eth_getLogs
	fr := map[string]interface{}{}
	if len(f.Addresses) > 0 {
		fr["address"] = f.Addresses
	}
	if f.FromBlock != nil {
		fr["fromBlock"] = fmt.Sprintf("0x%x", *f.FromBlock)
	}
	if f.ToBlock != nil {
		fr["toBlock"] = fmt.Sprintf("0x%x", *f.ToBlock)
	}
	if len(f.Topics) > 0 {
		// convert to interface slice
		ti := make([]interface{}, len(f.Topics))
		for i, ors := range f.Topics {
			if len(ors) == 0 {
				ti[i] = nil
				continue
			}
			// if single OR entry, use array of strings
			si := make([]string, len(ors))
			copy(si, ors)
			ti[i] = si
		}
		fr["topics"] = ti
	}

	var logsRaw []map[string]interface{}
	if err := e.rpcCall(ctx, "eth_getLogs", []interface{}{fr}, &logsRaw); err != nil {
		return nil, err
	}
	out := make([]entity.Log, 0, len(logsRaw))
	for _, m := range logsRaw {
		var lg entity.Log
		if addr, ok := m["address"].(string); ok {
			lg.Address = addr
		}
		if topics, ok := m["topics"].([]interface{}); ok {
			for _, t := range topics {
				if ts, ok := t.(string); ok {
					lg.Topics = append(lg.Topics, ts)
				}
			}
		}
		if data, ok := m["data"].(string); ok {
			b, _ := hexToBytes(data)
			lg.Data = b
		}
		if bn, ok := m["blockNumber"].(string); ok {
			n, _ := hexToUint64(bn)
			lg.BlockNumber = n
		}
		if txh, ok := m["transactionHash"].(string); ok {
			lg.TxHash = txh
		}
		if li, ok := m["logIndex"].(string); ok {
			ix, _ := hexToUint64(li)
			lg.LogIndex = uint32(ix)
		}
		out = append(out, lg)
	}
	return out, nil
}
