package entity

import (
	"errors"
	"math/big"
	"time"
)

type Transaction struct {
	ID   string `json:"id" db:"id"`
	From string `json:"from" db:"from"`
	// Chain is the logical chain name (e.g. "ETH", "POLYGON") used to select RPC.
	Chain    string   `json:"chain,omitempty" db:"chain"`
	To       *string  `json:"to,omitempty" db:"to"`
	Value    *big.Int `json:"value" db:"value"`
	Gas      uint64   `json:"gas" db:"gas"`
	GasPrice *big.Int `json:"gas_price" db:"gas_price"`
	// EIP-1559 fields (optional). If set, signer should produce a DynamicFeeTx.
	MaxPriorityFeePerGas *big.Int  `json:"max_priority_fee_per_gas,omitempty" db:"max_priority_fee_per_gas"`
	MaxFeePerGas         *big.Int  `json:"max_fee_per_gas,omitempty" db:"max_fee_per_gas"`
	Nonce                uint64    `json:"nonce" db:"nonce"`
	Data                 []byte    `json:"data,omitempty" db:"data"`
	ChainID              *big.Int  `json:"chain_id" db:"chain_id"`
	RawTxHex             string    `json:"raw_tx_hex,omitempty" db:"raw_tx_hex"`
	TxHash               string    `json:"tx_hash,omitempty" db:"tx_hash"`
	Status               TxStatus  `json:"status" db:"status"`
	CreatedAt            time.Time `json:"created_at" db:"created_at"`
	UpdatedAt            time.Time `json:"updated_at" db:"updated_at"`

	// Optional lifecycle timestamps
	SentAt      *time.Time `json:"sent_at,omitempty" db:"sent_at"`
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty" db:"confirmed_at"`

	// Failure reason
	ErrorMessage *string `json:"error_message,omitempty" db:"error_message"`
}

func NewTransaction(id, from string, to *string, value *big.Int, gas uint64, gasPrice *big.Int, data []byte, chainID *big.Int) *Transaction {
	now := time.Now().UTC()
	if value == nil {
		value = big.NewInt(0)
	}
	return &Transaction{
		ID:                   id,
		From:                 from,
		To:                   to,
		Value:                value,
		Gas:                  gas,
		GasPrice:             gasPrice,
		MaxPriorityFeePerGas: nil,
		MaxFeePerGas:         nil,
		Data:                 data,
		ChainID:              chainID,
		Status:               TxStatusPending,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
}

// State transition helpers
func (t *Transaction) MarkSigned(rawHex, txHash string) error {
	if t.Status != TxStatusPending {
		return errors.New("invalid state transition to signed")
	}
	t.RawTxHex = rawHex
	t.TxHash = txHash
	t.Status = TxStatusSigned
	t.UpdatedAt = time.Now().UTC()
	return nil
}

func (t *Transaction) MarkSent() error {
	if t.Status != TxStatusSigned {
		return errors.New("invalid state transition to sent")
	}
	now := time.Now().UTC()
	t.SentAt = &now
	t.Status = TxStatusSent
	t.UpdatedAt = now
	return nil
}

func (t *Transaction) MarkConfirmed() error {
	if t.Status != TxStatusSent {
		return errors.New("invalid state transition to confirmed")
	}
	now := time.Now().UTC()
	t.ConfirmedAt = &now
	t.Status = TxStatusConfirmed
	t.UpdatedAt = now
	return nil
}

func (t *Transaction) Fail(reason string) {
	now := time.Now().UTC()
	t.Status = TxStatusFailed
	t.ErrorMessage = &reason
	t.UpdatedAt = now
}
