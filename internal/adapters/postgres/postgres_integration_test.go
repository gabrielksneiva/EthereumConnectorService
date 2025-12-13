package postgres

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/ory/dockertest/v3"
	"go.uber.org/zap"

	"EthereumConnectorService/internal/domain/entity"
)

// This integration test spins a real Postgres via docker (dockertest), applies
// GORM migrations and exercises the Postgres repository implementation.
// It is intentionally named *_integration_test.go so CI can opt-in to run it.
func TestPostgresRepo_Integration(t *testing.T) {
	if os.Getenv("CI") == "true" && os.Getenv("RUN_INTEGRATION") != "true" {
		t.Skip("Skipping integration tests in CI unless RUN_INTEGRATION=true")
	}

	var db *sqlx.DB
	var dsn string

	// If running inside CI (GitHub Actions) use the provided service, otherwise use dockertest
	if os.Getenv("CI") == "true" && os.Getenv("RUN_INTEGRATION") == "true" {
		// GitHub Actions service is available on localhost:5432
		user := os.Getenv("POSTGRES_USER")
		if user == "" {
			user = "postgres"
		}
		pass := os.Getenv("POSTGRES_PASSWORD")
		if pass == "" {
			pass = "postgres"
		}
		dbname := os.Getenv("POSTGRES_DB")
		if dbname == "" {
			dbname = "ecs_test"
		}
		dsn = fmt.Sprintf("postgres://%s:%s@localhost:5432/%s?sslmode=disable", user, pass, dbname)
		var err error
		// try couple times to wait for the service
		for i := 0; i < 10; i++ {
			db, err = sqlx.Connect("pgx", dsn)
			if err == nil {
				if pingErr := db.Ping(); pingErr == nil {
					break
				}
			}
			time.Sleep(500 * time.Millisecond)
		}
		if db == nil {
			t.Fatalf("could not connect to CI postgres service: %v", db)
		}
		// apply migrations
		if err := MigrateWithGorm(context.Background(), dsn, zap.NewNop()); err != nil {
			t.Fatalf("migration failed: %v", err)
		}
	} else {
		pool, err := dockertest.NewPool("")
		if err != nil {
			t.Fatalf("could not create docker pool: %v", err)
		}

		resource, err := pool.RunWithOptions(&dockertest.RunOptions{
			Repository: "postgres",
			Tag:        "15-alpine",
			Env: []string{
				"POSTGRES_PASSWORD=secret",
				"POSTGRES_DB=ecsdb",
				"POSTGRES_USER=ecs",
			},
		})
		if err != nil {
			t.Fatalf("could not start resource: %v", err)
		}

		// ensure cleanup
		t.Cleanup(func() {
			_ = pool.Purge(resource)
		})

		// exponential backoff-retry, wait for container to be ready
		if err := pool.Retry(func() error {
			hostPort := resource.GetPort("5432/tcp")
			dsn = fmt.Sprintf("postgres://%s:%s@localhost:%s/%s?sslmode=disable", "ecs", "secret", hostPort, "ecsdb")
			var cerr error
			db, cerr = sqlx.Connect("pgx", dsn)
			if cerr != nil {
				return cerr
			}
			return db.Ping()
		}); err != nil {
			t.Fatalf("could not connect to docker postgres: %v", err)
		}

		// apply migrations using existing helper
		if err := MigrateWithGorm(context.Background(), dsn, zap.NewNop()); err != nil {
			t.Fatalf("migration failed: %v", err)
		}
	}

	repo := NewPostgresRepo(db)

	// create a sample transaction
	to := "0xbbb"
	tx := &entity.Transaction{
		ID:     uuid.NewString(),
		TxHash: "0xdeadbeef",
		Status: entity.TxStatusPending,
		From:   "0xaaa",
		To:     &to,
		Value:  big.NewInt(0),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := repo.Save(ctx, tx); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	got, err := repo.FindByID(ctx, tx.ID)
	if err != nil {
		t.Fatalf("find by id failed: %v", err)
	}
	if got.TxHash != tx.TxHash {
		t.Fatalf("unexpected txhash: want %s got %s", tx.TxHash, got.TxHash)
	}

	// update status
	if err := repo.UpdateStatus(ctx, tx.ID, entity.TxStatusConfirmed, map[string]interface{}{"tx_hash": "0xfeed"}); err != nil {
		t.Fatalf("update status failed: %v", err)
	}

	got2, err := repo.FindByHash(ctx, "0xfeed")
	if err != nil {
		t.Fatalf("find by hash failed: %v", err)
	}
	if got2.Status != entity.TxStatusConfirmed {
		t.Fatalf("status not updated: want %v got %v", entity.TxStatusConfirmed, got2.Status)
	}

	// create another pending tx and list pending
	tx2 := &entity.Transaction{ID: uuid.NewString(), TxHash: "0x2", Status: entity.TxStatusPending}
	if err := repo.Save(ctx, tx2); err != nil {
		t.Fatalf("save tx2 failed: %v", err)
	}
	pend, err := repo.ListPending(ctx, 10)
	if err != nil {
		t.Fatalf("list pending failed: %v", err)
	}
	if len(pend) == 0 {
		t.Fatalf("expected pending transactions, got none")
	}
}
