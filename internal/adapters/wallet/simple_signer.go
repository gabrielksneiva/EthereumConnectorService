package wallet

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"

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
	// Prefer explicit env var `WALLET_PRIVATE_KEY` (hex, with or without 0x).
	if v := os.Getenv("WALLET_PRIVATE_KEY"); v != "" {
		return New(v)
	}
	// Fallback to package test key to preserve existing behavior when env not set.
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
	// Prefer EIP-1559 DynamicFeeTx when max fee/priority are provided.
	var unsigned *types.Transaction
	if tx.MaxFeePerGas != nil || tx.MaxPriorityFeePerGas != nil {
		// Ensure priority fee is non-nil and non-zero to avoid node rejection
		tip := tx.MaxPriorityFeePerGas
		if tip == nil || tip.Sign() == 0 {
			tip = big.NewInt(1)
		}
		maxFee := tx.MaxFeePerGas
		if maxFee == nil {
			// conservative default: set maxFee = tip (may be insufficient if baseFee higher)
			maxFee = new(big.Int).Set(tip)
		}
		dyn := &types.DynamicFeeTx{
			ChainID:   tx.ChainID,
			Nonce:     tx.Nonce,
			To:        to,
			Value:     tx.Value,
			Gas:       tx.Gas,
			GasTipCap: tip,
			GasFeeCap: maxFee,
			Data:      tx.Data,
		}
		unsigned = types.NewTx(dyn)
	} else {
		// Fallback to legacy tx. Ensure GasPrice non-nil and non-zero to avoid "tip 0" errors.
		gp := tx.GasPrice
		if gp == nil || gp.Sign() == 0 {
			gp = big.NewInt(1)
		}
		legacy := &types.LegacyTx{
			Nonce:    tx.Nonce,
			To:       to,
			Value:    tx.Value,
			Gas:      tx.Gas,
			GasPrice: gp,
			Data:     tx.Data,
		}
		unsigned = types.NewTx(legacy)
	}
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
