package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"EthereumConnectorService/internal/domain/entity"
	"EthereumConnectorService/internal/domain/ports"
)

// PostgresRepo implements ports.TxRepositoryPort storing the transaction as JSONB.
// Schema (suggested):
// CREATE TABLE transactions (
//   id TEXT PRIMARY KEY,
//   payload JSONB NOT NULL,
//   status INT NOT NULL,
//   tx_hash TEXT,
//   created_at TIMESTAMPTZ NOT NULL,
//   updated_at TIMESTAMPTZ NOT NULL
// );

type PostgresRepo struct {
	db *sqlx.DB
}

func NewPostgresRepo(db *sqlx.DB) ports.TxRepositoryPort {
	return &PostgresRepo{db: db}
}

// helper to marshal/unmarshal transaction payload
func marshalTx(tx *entity.Transaction) ([]byte, error) {
	return json.Marshal(tx)
}

func unmarshalTx(data []byte) (*entity.Transaction, error) {
	var tx entity.Transaction
	if err := json.Unmarshal(data, &tx); err != nil {
		return nil, err
	}
	return &tx, nil
}

func (r *PostgresRepo) Save(ctx context.Context, tx *entity.Transaction) error {
	if tx == nil {
		return errors.New("nil tx")
	}
	now := time.Now().UTC()
	tx.CreatedAt = now
	tx.UpdatedAt = now
	payload, err := marshalTx(tx)
	if err != nil {
		return err
	}
	// store NULL for tx_hash when empty string to avoid violating unique constraint on empty values
	var txHashVal interface{}
	if tx.TxHash != "" {
		txHashVal = tx.TxHash
	} else {
		txHashVal = nil
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO transactions (id, payload, status, tx_hash, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6)`, tx.ID, payload, tx.Status.String(), txHashVal, tx.CreatedAt, tx.UpdatedAt)
	return err
}

func (r *PostgresRepo) UpdateStatus(ctx context.Context, txID string, status entity.TxStatus, updates map[string]interface{}) error {
	// read-modify-write approach for simplicity
	var payloadData []byte
	err := r.db.GetContext(ctx, &payloadData, `SELECT payload FROM transactions WHERE id=$1`, txID)
	if err != nil {
		if err == sql.ErrNoRows {
			return errors.New("tx not found")
		}
		return err
	}
	tx, err := unmarshalTx(payloadData)
	if err != nil {
		return err
	}
	tx.Status = status
	tx.UpdatedAt = time.Now().UTC()
	if v, ok := updates["tx_hash"]; ok {
		if hs, ok2 := v.(string); ok2 {
			tx.TxHash = hs
		}
	}
	if v, ok := updates["raw_tx_hex"]; ok {
		if s, ok2 := v.(string); ok2 {
			tx.RawTxHex = s
		}
	}
	if v, ok := updates["error_message"]; ok {
		if s, ok2 := v.(string); ok2 {
			tx.ErrorMessage = &s
		}
	}
	if v, ok := updates["confirmed_at"]; ok {
		if t, ok2 := v.(time.Time); ok2 {
			tx.ConfirmedAt = &t
		}
	}
	payload, err := marshalTx(tx)
	if err != nil {
		return err
	}
	// when updating, write NULL for tx_hash if empty to avoid storing empty string
	var txHashVal interface{}
	if tx.TxHash != "" {
		txHashVal = tx.TxHash
	} else {
		txHashVal = nil
	}
	_, err = r.db.ExecContext(ctx, `UPDATE transactions SET payload=$1, status=$2, tx_hash=$3, updated_at=$4 WHERE id=$5`, payload, tx.Status.String(), txHashVal, tx.UpdatedAt, tx.ID)
	return err
}

func (r *PostgresRepo) FindByID(ctx context.Context, id string) (*entity.Transaction, error) {
	var payloadData []byte
	err := r.db.GetContext(ctx, &payloadData, `SELECT payload FROM transactions WHERE id=$1`, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("not found")
		}
		return nil, err
	}
	return unmarshalTx(payloadData)
}

func (r *PostgresRepo) FindByHash(ctx context.Context, hash string) (*entity.Transaction, error) {
	var payloadData []byte
	err := r.db.GetContext(ctx, &payloadData, `SELECT payload FROM transactions WHERE tx_hash=$1`, hash)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("not found")
		}
		return nil, err
	}
	return unmarshalTx(payloadData)
}

func (r *PostgresRepo) ListPending(ctx context.Context, limit int) (res []*entity.Transaction, err error) {
	q := `SELECT payload FROM transactions WHERE status=$1 ORDER BY created_at LIMIT $2`
	rows, err := r.db.QueryxContext(ctx, q, entity.TxStatusPending.String(), limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			if err == nil {
				err = cerr
			}
		}
	}()
	for rows.Next() {
		var payloadData []byte
		if err := rows.Scan(&payloadData); err != nil {
			return nil, err
		}
		tx, err := unmarshalTx(payloadData)
		if err != nil {
			return nil, err
		}
		res = append(res, tx)
	}
	return res, nil
}
