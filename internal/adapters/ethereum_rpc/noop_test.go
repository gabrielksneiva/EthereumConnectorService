package ethereum_rpc

import (
	"context"
	"testing"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"
)

func TestNoopEthMethodsReturnUnsupported(t *testing.T) {
	t.Parallel()
	n := NewNoop()
	if _, err := n.SendRawTransaction(context.Background(), "", []byte{0x1}); err == nil {
		t.Fatalf("expected error from SendRawTransaction")
	}
	if _, err := n.SendRawTransactionHex(context.Background(), "", "0x01"); err == nil {
		t.Fatalf("expected error from SendRawTransactionHex")
	}
	if _, err := n.GetBalance(context.Background(), "0x0"); err == nil {
		t.Fatalf("expected error from GetBalance")
	}
	if _, err := n.GetNonce(context.Background(), "0x0"); err == nil {
		t.Fatalf("expected error from GetNonce")
	}
	if _, err := n.GetBlockNumber(context.Background()); err == nil {
		t.Fatalf("expected error from GetBlockNumber")
	}
	if _, err := n.GetTransactionReceipt(context.Background(), "0x0"); err == nil {
		t.Fatalf("expected error from GetTransactionReceipt")
	}
	// pass empty filter
	var lf interface{} = struct{}{}
	_ = lf
	if _, err := n.GetLogs(context.Background(), entity.LogFilter{}); err == nil {
		t.Fatalf("expected error from GetLogs")
	}
	// Also assert the exported error is ports.ErrUnsupported
	if _, err := n.SendRawTransaction(context.Background(), "", nil); err != ports.ErrUnsupported {
		t.Fatalf("expected ports.ErrUnsupported, got %v", err)
	}
}
