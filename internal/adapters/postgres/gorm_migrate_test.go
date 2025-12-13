package postgres

import (
	"context"
	"testing"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// fake lifecycle for tests
type fakeLC struct {
	hooks []fx.Hook
}

func (f *fakeLC) Append(h fx.Hook) { f.hooks = append(f.hooks, h) }

func TestGormMigrate_TableName(t *testing.T) {
	t.Parallel()
	g := TransactionGorm{}
	if g.TableName() == "" {
		t.Fatalf("expected table name non-empty")
	}
}

func TestTransactionGorm_TableName(t *testing.T) {
	if (TransactionGorm{}).TableName() != "transactions" {
		t.Fatalf("unexpected table name")
	}
}

func TestMigrateWithGorm_InvalidDSN(t *testing.T) {
	t.Parallel()
	// Use an invalid DSN to force an error path in MigrateWithGorm
	err := MigrateWithGorm(context.Background(), "invalid_dsn", zap.NewNop())
	if err == nil {
		t.Fatalf("expected error for invalid DSN")
	}
}

func TestMigrateOnStart_AppendsHook(t *testing.T) {
	t.Parallel()
	// use package-level fakeLC
	fl := &fakeLC{}
	logger := zap.NewNop()
	MigrateOnStart(fl, logger)
	if len(fl.hooks) == 0 {
		t.Fatalf("expected hook appended")
	}
	// invoke OnStart which should attempt migration and likely return an error due to invalid DSN
	if err := fl.hooks[0].OnStart(context.Background()); err == nil {
		t.Fatalf("expected error from migration OnStart with no DB")
	}
}
