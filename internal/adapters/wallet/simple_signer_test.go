package wallet

import (
	"context"
	"math/big"
	"testing"

	"EthereumConnectorService/internal/domain/entity"
)

func TestNew_InvalidKey(t *testing.T) {
	t.Parallel()
	if _, err := New("zz-not-hex"); err == nil {
		t.Fatalf("expected error for invalid private key hex")
	}
}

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

func TestNew_With0xPrefix(t *testing.T) {
	t.Parallel()
	// same key as tests but with 0x prefix
	key := "0x60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83"
	s, err := New(key)
	if err != nil {
		t.Fatalf("expected New with 0x prefix to succeed: %v", err)
	}
	if s == nil {
		t.Fatalf("expected signer instance")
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

func TestSignTransaction_DynamicFee_DefaultsAndValues(t *testing.T) {
	s, err := New("60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83")
	if err != nil {
		t.Fatalf("failed new signer: %v", err)
	}
	to := "0x0000000000000000000000000000000000000001"
	// case: tip provided as zero -> fallback to 1, maxFee nil -> default to tip
	tx := entity.NewTransaction("d1", s.addr.Hex(), &to, big.NewInt(1), 21000, nil, nil, nil)
	tx.MaxPriorityFeePerGas = big.NewInt(0) // zero -> fallback
	tx.MaxFeePerGas = nil
	tx.ChainID = big.NewInt(1)
	_, err = s.SignTransaction(context.Background(), tx)
	if err != nil {
		t.Fatalf("dynamic fee default sign failed: %v", err)
	}

	// case: explicit tip and max fee
	tx2 := entity.NewTransaction("d2", s.addr.Hex(), &to, big.NewInt(1), 21000, nil, nil, nil)
	tx2.MaxPriorityFeePerGas = big.NewInt(2)
	tx2.MaxFeePerGas = big.NewInt(5)
	tx2.ChainID = big.NewInt(1)
	_, err = s.SignTransaction(context.Background(), tx2)
	if err != nil {
		t.Fatalf("dynamic fee explicit sign failed: %v", err)
	}
}

func TestSignTransaction_ContractCreation(t *testing.T) {
	s, err := New("60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83")
	if err != nil {
		t.Fatalf("failed new signer: %v", err)
	}
	// To == nil means contract creation
	tx := entity.NewTransaction("c1", s.addr.Hex(), nil, big.NewInt(0), 21000, nil, []byte{1, 2, 3}, nil)
	_, err = s.SignTransaction(context.Background(), tx)
	if err != nil {
		t.Fatalf("contract creation sign failed: %v", err)
	}
}
