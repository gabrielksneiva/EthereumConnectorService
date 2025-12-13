package postgres

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"

	"EthereumConnectorService/internal/domain/entity"
)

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
