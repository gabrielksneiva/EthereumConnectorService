package postgres

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"
)

// Test MigrateWithGorm returns an error when provided an invalid DSN.
func TestMigrateWithGorm_InvalidDSN(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Expect an error because DSN is invalid/unreachable
	if err := MigrateWithGorm(ctx, "invalid-dsn", zap.NewNop()); err == nil {
		t.Fatalf("expected error for invalid dsn")
	}
}
