package app

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
)

func TestProvidePostgresRepo_Nil(t *testing.T) {
	repo, err := ProvidePostgresRepo(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo == nil {
		t.Fatalf("expected non-nil repo")
	}
}

func TestProvidePostgresRepo_WithDB(t *testing.T) {
	sqlDB, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	db := sqlx.NewDb(sqlDB, "pgx")
	defer db.Close()

	repo, err := ProvidePostgresRepo(db)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo == nil {
		t.Fatalf("expected non-nil repo")
	}
}

func TestProvideEthereumRPC(t *testing.T) {
	send, query, err := ProvideEthereumRPC(zap.NewNop())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if send == nil || query == nil {
		t.Fatalf("expected non-nil clients")
	}
}

func TestProvideWalletSigner(t *testing.T) {
	s, err := ProvideWalletSigner()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s == nil {
		t.Fatalf("expected signer")
	}
}

func TestProvideHTTPServer(t *testing.T) {
	_, err := ProvideHTTPServer()
	if err == nil {
		t.Fatalf("expected error from ProvideHTTPServer")
	}
}
