package wallet

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"EthereumConnectorService/internal/domain/entity"
)

type SimpleSigner struct {
	priv *ecdsa.PrivateKey
	addr common.Address
}

// NewFromEnv creates a SimpleSigner from WALLET_PRIVATE_KEY env var (hex, with or without 0x)
func NewFromEnv() (*SimpleSigner, error) {
	k := "60d370a5f1359dfdac6bb160a095cc52d2b827d824f99ebeb413af888bdeea83"

	return New(k)
}

func New(privateKeyHex string) (*SimpleSigner, error) {
	s := privateKeyHex
	if len(s) >= 2 && s[:2] == "0x" {
		s = s[2:]
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid private key hex: %w", err)
	}
	priv, err := crypto.ToECDSA(b)
	if err != nil {
		return nil, fmt.Errorf("failed parse private key: %w", err)
	}
	addr := crypto.PubkeyToAddress(priv.PublicKey)
	return &SimpleSigner{priv: priv, addr: addr}, nil
}

func (s *SimpleSigner) SignTransaction(ctx context.Context, tx *entity.Transaction) ([]byte, error) {
	var to *common.Address
	if tx.To != nil {
		a := common.HexToAddress(*tx.To)
		to = &a
	}
	legacy := &types.LegacyTx{
		Nonce:    tx.Nonce,
		To:       to,
		Value:    tx.Value,
		Gas:      tx.Gas,
		GasPrice: tx.GasPrice,
		Data:     tx.Data,
	}
	unsigned := types.NewTx(legacy)
	var signer types.Signer
	if tx.ChainID != nil {
		signer = types.LatestSignerForChainID(tx.ChainID)
	} else {
		signer = types.HomesteadSigner{}
	}
	signed, err := types.SignTx(unsigned, signer, s.priv)
	if err != nil {
		return nil, err
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (s *SimpleSigner) Address(ctx context.Context) (string, error) {
	return s.addr.Hex(), nil
}

func (s *SimpleSigner) SignHash(ctx context.Context, hash []byte) ([]byte, error) {
	sig, err := crypto.Sign(hash, s.priv)
	if err != nil {
		return nil, err
	}
	return sig, nil
}
