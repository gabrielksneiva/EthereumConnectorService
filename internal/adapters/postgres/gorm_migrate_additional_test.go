package postgres

import (
	"context"
	"testing"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestTransactionGorm_TableName(t *testing.T) {
	var tg TransactionGorm
	if tg.TableName() != "transactions" {
		t.Fatalf("expected transactions table name, got %s", tg.TableName())
	}
}

// fake lifecycle to capture appended hooks
type fakeLifecycle struct{ hooks []fx.Hook }

func (f *fakeLifecycle) Append(h fx.Hook) { f.hooks = append(f.hooks, h) }

func TestMigrateOnStart_AppendsHook(t *testing.T) {
	fl := &fakeLifecycle{}
	// call MigrateOnStart which should append a hook to lifecycle
	MigrateOnStart(fl, zap.NewNop())
	if len(fl.hooks) == 0 {
		t.Fatalf("expected hook appended to lifecycle")
	}
}

func TestMigrateOnStart_OnStartInvokeReturnsError(t *testing.T) {
	fl := &fakeLifecycle{}
	// call MigrateOnStart which should append a hook to lifecycle
	MigrateOnStart(fl, zap.NewNop())
	if len(fl.hooks) == 0 {
		t.Fatalf("expected hook appended to lifecycle")
	}
	// invoking OnStart should attempt to run MigrateWithGorm and likely return an error when no DB is reachable
	if err := fl.hooks[0].OnStart(context.Background()); err == nil {
		t.Fatalf("expected OnStart to return error when DB unreachable")
	}
}

func TestMigrateWithGorm_InvalidDSN_ReturnsError(t *testing.T) {
	// invalid DSN should cause gorm.Open to return an error
	if err := MigrateWithGorm(context.Background(), "not-a-valid-dsn", zap.NewNop()); err == nil {
		t.Fatalf("expected error for invalid dsn")
	}
}
