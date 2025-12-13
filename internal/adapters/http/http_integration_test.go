package httpadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/ory/dockertest/v3"
	"go.uber.org/zap"

	"EthereumConnectorService/internal/adapters/postgres"
	"EthereumConnectorService/internal/domain/service"
)

// Reuse mocks defined in `fiber_server_test.go` (repoMock, signerMock, senderMock, queryMock, pubMock)

// TestHTTPServer_Integration starts a Postgres (or connects to CI service), sets up repo+service and runs the HTTP server.
func TestHTTPServer_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration in short mode")
	}

	// Start or connect to Postgres (reuse logic similar to postgres integration test)
	var db *sqlx.DB
	var dsn string

	if os.Getenv("CI") == "true" && os.Getenv("RUN_INTEGRATION") != "true" {
		t.Skip("Skipping integration tests in CI unless RUN_INTEGRATION=true")
	}

	if os.Getenv("CI") == "true" && os.Getenv("RUN_INTEGRATION") == "true" {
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
			t.Fatalf("could not connect to CI postgres service")
		}
		if err := postgres.MigrateWithGorm(context.Background(), dsn, zap.NewNop()); err != nil {
			t.Fatalf("migration failed: %v", err)
		}
	} else {
		// Use dockertest for local runs
		pool, err := dockertest.NewPool("")
		if err != nil {
			t.Fatalf("could not create docker pool: %v", err)
		}
		resource, err := pool.RunWithOptions(&dockertest.RunOptions{
			Repository: "postgres",
			Tag:        "15-alpine",
			Env:        []string{"POSTGRES_PASSWORD=secret", "POSTGRES_DB=ecsdb", "POSTGRES_USER=ecs"},
		})
		if err != nil {
			t.Fatalf("could not start resource: %v", err)
		}
		t.Cleanup(func() { _ = pool.Purge(resource) })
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
		if err := postgres.MigrateWithGorm(context.Background(), dsn, zap.NewNop()); err != nil {
			t.Fatalf("migrate failed: %v", err)
		}
	}

	// apply migrations
	if dsn == "" {
		t.Fatalf("dsn not configured")
	}
	if err := postgres.MigrateWithGorm(context.Background(), dsn, zap.NewNop()); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}

	repo := postgres.NewPostgresRepo(db)
	txSvc := service.NewTransactionService(repo, &signerMock{}, &senderMock{}, &queryMock{}, &pubMock{}, zap.NewNop())

	// start HTTP server on an available port
	addr := ":8086"
	_ = os.Setenv("HTTP_ADDR", addr)
	s, err := NewFiberServer(zap.NewNop(), txSvc)
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	go func() {
		_ = s.app.Listen(addr)
	}()
	// wait a bit for server
	time.Sleep(300 * time.Millisecond)

	// Create transaction via HTTP
	reqBody := `{"to":"0xabc","value":"1"}`
	resp, err := http.Post("http://localhost:8086/v1/transaction", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("post failed: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	id, ok := body["id"]
	if !ok || id == "" {
		t.Fatalf("missing id in response")
	}

	// GET transaction
	getResp, err := http.Get("http://localhost:8086/v1/transaction/" + id)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", getResp.StatusCode)
	}

	// cleanup
	_ = db.Close()
}
