package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"testing"
	"time"

	"EthereumConnectorService/internal/domain/entity"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestMarshalUnmarshalTx(t *testing.T) {
	tx := entity.NewTransaction("id", "from", nil, nil, 0, nil, nil, nil)
	b, err := marshalTx(tx)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	// ensure JSON produced
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("json unmarshal failed: %v", err)
	}

	got, err := unmarshalTx(b)
	if err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if got.ID != "id" {
		t.Fatalf("unexpected id")
	}
}

func TestNewPostgresRepo_nilDB(t *testing.T) {
	t.Parallel()
	var db *sqlx.DB = nil
	r := NewPostgresRepo(db)
	if r == nil {
		t.Fatalf("expected repo instance")
	}
}

func TestSave_ExecError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	tx := entity.NewTransaction("saveErr", "from", nil, nil, 21000, nil, nil, nil)

	// cause Exec to fail
	mock.ExpectExec("INSERT INTO transactions").WillReturnError(errors.New("exec fail"))
	if err := repo.Save(context.Background(), tx); err == nil {
		t.Fatalf("expected error from Exec")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateStatus_SelectError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("txx").WillReturnError(errors.New("select fail"))
	err = repo.UpdateStatus(context.Background(), "txx", entity.TxStatusSent, nil)
	if err == nil {
		t.Fatalf("expected error when select fails")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateStatus_UnmarshalError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	// return invalid JSON payload to trigger unmarshal error
	rows := sqlmock.NewRows([]string{"payload"}).AddRow([]byte("not json"))
	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("bad").WillReturnRows(rows)

	err = repo.UpdateStatus(context.Background(), "bad", entity.TxStatusSent, nil)
	if err == nil {
		t.Fatalf("expected unmarshal error for invalid payload")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUnmarshalTx_InvalidJSON(t *testing.T) {
	t.Parallel()
	_, err := unmarshalTx([]byte("not json"))
	if err == nil {
		t.Fatalf("expected error for invalid json")
	}
}

func TestSave_NilTx(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)
	if err := repo.Save(context.Background(), nil); err == nil {
		t.Fatalf("expected error for nil tx")
	}
}

func TestMarshalUnmarshalTx_Roundtrip(t *testing.T) {
	t.Parallel()
	tx := &entity.Transaction{
		ID:     "t1",
		To:     func() *string { s := "0xabc"; return &s }(),
		Status: entity.TxStatusPending,
	}
	b, err := marshalTx(tx)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	got, err := unmarshalTx(b)
	if err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if got.ID != tx.ID {
		t.Fatalf("id mismatch")
	}
}

func TestSave_SuccessAndFindByHash(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	tx := entity.NewTransaction("save1", "from", nil, nil, 21000, nil, nil, nil)
	payload, err := marshalTx(tx)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	// expect insert exec
	mock.ExpectExec("INSERT INTO transactions").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := repo.Save(context.Background(), tx); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	// prepare FindByHash
	rows := sqlmock.NewRows([]string{"payload"}).AddRow(payload)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE tx_hash=\\$1").WithArgs("hash1").WillReturnRows(rows)

	got, err := repo.FindByHash(context.Background(), "hash1")
	if err != nil {
		t.Fatalf("find by hash failed: %v", err)
	}
	if got == nil || got.ID == "" {
		t.Fatalf("unexpected result from FindByHash: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestFindByID_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WillReturnError(sql.ErrNoRows)

	_, err = repo.FindByID(context.Background(), "nope")
	if err == nil {
		t.Fatalf("expected not found error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateStatusAndFindByID_ListPending(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	// prepare an existing transaction payload
	tx := entity.NewTransaction("tx1", "from", nil, nil, 21000, nil, nil, nil)
	b, err := json.Marshal(tx)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	// Expect SELECT for UpdateStatus
	rows := sqlmock.NewRows([]string{"payload"}).AddRow(b)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("tx1").WillReturnRows(rows)

	// Expect UPDATE exec
	mock.ExpectExec("UPDATE transactions SET payload=").WillReturnResult(sqlmock.NewResult(1, 1))

	if err := repo.UpdateStatus(context.Background(), "tx1", entity.TxStatusSent, map[string]interface{}{"tx_hash": "0xabc"}); err != nil {
		t.Fatalf("update status: %v", err)
	}

	// Expect SELECT for FindByID
	rows2 := sqlmock.NewRows([]string{"payload"}).AddRow(b)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("tx1").WillReturnRows(rows2)

	got, err := repo.FindByID(context.Background(), "tx1")
	if err != nil {
		t.Fatalf("find by id: %v", err)
	}
	if got.ID != tx.ID {
		t.Fatalf("unexpected id: %s", got.ID)
	}

	// ListPending
	rows3 := sqlmock.NewRows([]string{"payload"}).AddRow(b)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE status=\\$1 ORDER BY created_at LIMIT \\$2").WillReturnRows(rows3)
	list, err := repo.ListPending(context.Background(), 10)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(list) != 1 || list[0].ID != tx.ID {
		t.Fatalf("list pending mismatch: %+v", list)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateStatus_AdditionalFields(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	tx := entity.NewTransaction("u1", "from", nil, nil, 21000, nil, nil, nil)
	bInit, err := json.Marshal(tx)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	// SELECT for UpdateStatus returns initial payload
	rows := sqlmock.NewRows([]string{"payload"}).AddRow(bInit)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("u1").WillReturnRows(rows)

	// Expect UPDATE exec
	mock.ExpectExec("UPDATE transactions SET payload=").WillReturnResult(sqlmock.NewResult(1, 1))

	// Call UpdateStatus with extra fields
	now := time.Now().UTC()
	if err := repo.UpdateStatus(context.Background(), "u1", entity.TxStatusConfirmed, map[string]interface{}{"raw_tx_hex": "0xabc", "error_message": "oops", "confirmed_at": now}); err != nil {
		t.Fatalf("update status failed: %v", err)
	}

	// Prepare a payload that reflects updated fields for subsequent FindByID
	updated := *tx
	updated.RawTxHex = "0xabc"
	em := "oops"
	updated.ErrorMessage = &em
	updated.ConfirmedAt = &now
	updated.Status = entity.TxStatusConfirmed
	bUpd, err := json.Marshal(&updated)
	if err != nil {
		t.Fatalf("marshal updated: %v", err)
	}

	rows2 := sqlmock.NewRows([]string{"payload"}).AddRow(bUpd)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("u1").WillReturnRows(rows2)

	got, err := repo.FindByID(context.Background(), "u1")
	if err != nil {
		t.Fatalf("find by id after update failed: %v", err)
	}
	if got.RawTxHex != "0xabc" {
		t.Fatalf("raw tx hex not updated: %s", got.RawTxHex)
	}
	if got.ErrorMessage == nil || *got.ErrorMessage != "oops" {
		t.Fatalf("error message not set: %v", got.ErrorMessage)
	}
	if got.ConfirmedAt == nil || got.Status != entity.TxStatusConfirmed {
		t.Fatalf("confirmed_at or status not set: %v %v", got.ConfirmedAt, got.Status)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpdateStatus_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	// SELECT for UpdateStatus returns no rows
	mock.ExpectQuery("SELECT payload FROM transactions WHERE id=\\$1").WithArgs("missing").WillReturnError(sql.ErrNoRows)

	err = repo.UpdateStatus(context.Background(), "missing", entity.TxStatusSent, nil)
	if err == nil {
		t.Fatalf("expected error when tx not found")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestFindByHash_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	mock.ExpectQuery("SELECT payload FROM transactions WHERE tx_hash=\\$1").WithArgs("nohash").WillReturnError(sql.ErrNoRows)

	_, err = repo.FindByHash(context.Background(), "nohash")
	if err == nil {
		t.Fatalf("expected not found error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestListPending_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	sqlxdb := sqlx.NewDb(db, "pgx")
	repo := NewPostgresRepo(sqlxdb)

	// create a sample transaction and marshal
	tx := entity.NewTransaction(uuid.New().String(), "0xfrom", nil, big.NewInt(123), 21000, big.NewInt(1), nil, nil)
	b, err := json.Marshal(tx)
	require.NoError(t, err)

	rows := sqlmock.NewRows([]string{"payload"}).AddRow(b)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM transactions WHERE status=$1 ORDER BY created_at LIMIT $2")).
		WithArgs(entity.TxStatusPending.String(), 10).
		WillReturnRows(rows)

	res, err := repo.ListPending(context.Background(), 10)
	require.NoError(t, err)
	require.Len(t, res, 1)
	require.Equal(t, tx.ID, res[0].ID)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestFindByHash_NotFoundAndError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	sqlxdb := sqlx.NewDb(db, "pgx")
	repo := NewPostgresRepo(sqlxdb)

	// Simulate not found: return empty rows
	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM transactions WHERE tx_hash=$1")).
		WithArgs("missing").
		WillReturnRows(sqlmock.NewRows([]string{"payload"}))

	tx, err := repo.FindByHash(context.Background(), "missing")
	require.Error(t, err)
	require.Nil(t, tx)

	// Simulate DB error
	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM transactions WHERE tx_hash=$1")).
		WithArgs("bad").
		WillReturnError(driver.ErrBadConn)

	tx, err = repo.FindByHash(context.Background(), "bad")
	require.Error(t, err)
	require.Nil(t, tx)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListPending_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	sqlxdb := sqlx.NewDb(db, "pgx")
	repo := NewPostgresRepo(sqlxdb)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM transactions WHERE status=$1 ORDER BY created_at LIMIT $2")).
		WithArgs("pending", 100).
		WillReturnError(driver.ErrBadConn)

	_, err = repo.ListPending(context.Background(), 100)
	require.Error(t, err)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSave_SetsTimestamps(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	tx := entity.NewTransaction("time1", "from", nil, nil, 21000, nil, nil, nil)

	mock.ExpectExec("INSERT INTO transactions").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := repo.Save(context.Background(), tx); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if tx.CreatedAt.IsZero() || tx.UpdatedAt.IsZero() {
		t.Fatalf("expected timestamps to be set")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestListPending_Empty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	// return no rows
	rows := sqlmock.NewRows([]string{"payload"})
	mock.ExpectQuery("SELECT payload FROM transactions WHERE status=\\$1 ORDER BY created_at LIMIT \\$2").WillReturnRows(rows)
	// Call ListPending: since no rows the result should be empty slice
	list, err := repo.ListPending(context.Background(), 10)
	if err != nil {
		t.Fatalf("list pending failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list, got %v", list)
	}
	_ = mock.ExpectationsWereMet()
}

func TestListPending_UnmarshalError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	sx := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRepo(sx)

	// return a row with invalid JSON payload to trigger unmarshal error in ListPending
	rows := sqlmock.NewRows([]string{"payload"}).AddRow([]byte("not-json"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT payload FROM transactions WHERE status=$1 ORDER BY created_at LIMIT $2")).WillReturnRows(rows)

	_, err = repo.ListPending(context.Background(), 5)
	if err == nil {
		t.Fatalf("expected unmarshal error from ListPending")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

// driverVal helper to return driver.Value for sqlmock
type driverVal struct{ Val []byte }

func (d driverVal) Value() (driver.Value, error) { return d.Val, nil }

func TestListPending_ReturnsTransactions(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	db := sqlx.NewDb(sqlDB, "pgx")
	defer db.Close()

	tx := &entity.Transaction{ID: "id1", TxHash: "0x1", Status: entity.TxStatusPending}
	b, _ := json.Marshal(tx)

	rows := sqlmock.NewRows([]string{"payload"}).AddRow(b)
	mock.ExpectQuery("SELECT payload FROM transactions WHERE status").WithArgs(tx.Status.String(), 10).WillReturnRows(rows)

	repo := NewPostgresRepo(db)
	res, err := repo.ListPending(context.Background(), 10)
	if err != nil {
		t.Fatalf("ListPending error: %v", err)
	}
	if len(res) != 1 || res[0].ID != tx.ID {
		t.Fatalf("unexpected result: %+v", res)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestFindByID_SQLMockError(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	db := sqlx.NewDb(sqlDB, "pgx")
	defer db.Close()

	mock.ExpectQuery("SELECT payload FROM transactions WHERE id").WithArgs("nope").WillReturnError(sqlmock.ErrCancelled)

	repo := NewPostgresRepo(db)
	_, err = repo.FindByID(context.Background(), "nope")
	if err == nil {
		t.Fatalf("expected error for FindByID")
	}
}
