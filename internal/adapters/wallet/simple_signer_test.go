package wallet

import (
	"context"
	"math/big"
	"testing"

	"EthereumConnectorService/internal/domain/entity"
)

func TestSimpleSignerSign_NoPanic(t *testing.T) {
	t.Parallel()
	// use the package-provided helper to construct a signer
	s, err := NewFromEnv()
	if err != nil {
		t.Fatalf("failed creating signer: %v", err)
	}
	_, err = s.SignHash(context.TODO(), []byte("hello"))
	if err != nil {
		t.Logf("sign returned error: %v", err)
	}
}

func TestSimpleSigner_New_and_sign(t *testing.T) {
	s, err := New("60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83")
	if err != nil {
		t.Fatalf("failed new signer: %v", err)
	}
	if s == nil {
		t.Fatalf("expected signer")
	}

	addr, err := s.Address(context.Background())
	if err != nil || addr == "" {
		t.Fatalf("expected address, got %v %v", addr, err)
	}

	// sign a simple hash
	sig, err := s.SignHash(context.Background(), []byte("hashhashhashhashhashhashhashhash"))
	if err != nil {
		t.Fatalf("sign hash failed: %v", err)
	}
	if len(sig) == 0 {
		t.Fatalf("expected signature bytes")
	}

	// sign a simple transaction
	to := "0x0000000000000000000000000000000000000001"
	tx := entity.NewTransaction("tx1", addr, &to, big.NewInt(1), 21000, nil, nil, nil)
	raw, err := s.SignTransaction(context.Background(), tx)
	if err != nil {
		t.Fatalf("sign tx failed: %v", err)
	}
	if len(raw) == 0 {
		t.Fatalf("expected raw tx bytes")
	}
}

func TestSimpleSigner_New_InvalidKey(t *testing.T) {
	if _, err := New("badkey"); err == nil {
		t.Fatalf("expected error for invalid private key hex")
	}
}

func TestSignTransaction_WithChainID(t *testing.T) {
	s, err := New("60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83")
	if err != nil {
		t.Fatalf("failed new signer: %v", err)
	}
	to := "0x0000000000000000000000000000000000000001"
	tx := entity.NewTransaction("txchain", s.addr.Hex(), &to, big.NewInt(1), 21000, nil, nil, nil)
	tx.ChainID = big.NewInt(1)
	_, err = s.SignTransaction(context.Background(), tx)
	if err != nil {
		t.Fatalf("sign with chain id failed: %v", err)
	}
}
