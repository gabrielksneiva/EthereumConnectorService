package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.uber.org/zap"

	dockertest "github.com/ory/dockertest/v3"
	"github.com/ory/dockertest/v3/docker"
)

// This integration test attempts to start a temporary Postgres container using
// dockertest and call MigrateWithGorm against it. If Docker is not available
// or cannot be used, the test will be skipped.
func TestMigrateWithGorm_Integration(t *testing.T) {
	// proceed (do not skip by default)

	pool, err := dockertest.NewPool("")
	if err != nil {
		t.Skipf("dockertest not available: %v", err)
	}

	// pull and run postgres
	opts := &dockertest.RunOptions{
		Repository: "postgres",
		Tag:        "15-alpine",
		Env: []string{
			"POSTGRES_USER=ecs",
			"POSTGRES_PASSWORD=secret",
			"POSTGRES_DB=ecs",
		},
		// small tweak to ensure faster startup
		ExposedPorts: []string{"5432/tcp"},
	}
	hostConfigModifier := func(hc *docker.HostConfig) {
		hc.AutoRemove = true
		hc.RestartPolicy = docker.RestartPolicy{Name: "no"}
	}

	resource, err := pool.RunWithOptions(opts, hostConfigModifier)
	if err != nil {
		t.Skipf("could not start postgres container: %v", err)
	}
	defer func() {
		_ = pool.Purge(resource)
	}()

	// exponential backoff-retry to wait for container to be ready
	var dsn string
	if err := pool.Retry(func() error {
		port := resource.GetPort("5432/tcp")
		dsn = fmt.Sprintf("host=localhost port=%s user=ecs password=secret dbname=ecs sslmode=disable", port)
		// call migrations; if it returns an error we'll retry until ready
		logger := zap.NewNop()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := MigrateWithGorm(ctx, dsn, logger); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("migration failed after retries: %v", err)
	}

	// sanity: MigrateWithGorm should have succeeded at least once; report DSN
	t.Logf("migrations applied to %s", dsn)
}
