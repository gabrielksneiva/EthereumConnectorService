package postgres
package postgres

import (
    "database/sql/driver"
    "regexp"
    "testing"

    "github.com/DATA-DOG/go-sqlmock"
    "github.com/stretchr/testify/require"
)

func TestFindByHash_NotFoundAndError(t *testing.T) {
    db, mock, err := sqlmock.New()
    require.NoError(t, err)
    defer db.Close()

    repo := NewPostgresRepo(db)

    // Simulate not found: return empty rows
    mock.ExpectQuery(regexp.QuoteMeta("SELECT id, hash FROM transactions WHERE hash = $1 LIMIT 1")).
        WithArgs("missing").
        WillReturnRows(sqlmock.NewRows([]string{"id", "hash"}))

    tx, err := repo.FindByHash("missing")
    require.Error(t, err)
    require.Nil(t, tx)

    // Simulate DB error
    mock.ExpectQuery(regexp.QuoteMeta("SELECT id, hash FROM transactions WHERE hash = $1 LIMIT 1")).
        WithArgs("bad").
        WillReturnError(driver.ErrBadConn)

    tx, err = repo.FindByHash("bad")
    require.Error(t, err)
    require.Nil(t, tx)

    require.NoError(t, mock.ExpectationsWereMet())
}

func TestListPending_QueryError(t *testing.T) {
    db, mock, err := sqlmock.New()
    require.NoError(t, err)
    defer db.Close()

    repo := NewPostgresRepo(db)

    mock.ExpectQuery(regexp.QuoteMeta("SELECT id, hash, status FROM transactions WHERE status = $1 ORDER BY id ASC LIMIT $2 OFFSET $3")).
        WithArgs("pending", 100, 0).
        WillReturnError(driver.ErrBadConn)

    _, err = repo.ListPending(100, 0)
    require.Error(t, err)

    require.NoError(t, mock.ExpectationsWereMet())
}
