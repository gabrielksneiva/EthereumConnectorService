package postgres

import (
	"context"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// MigrateOnStart is an fx.Invoke-compatible function that runs GORM migrations
// during application startup. It reads `DATABASE_URL` from the environment and
// calls MigrateWithGorm. The migrator lives in the Postgres adapter (infra),
// preserving Hexagonal boundaries.
func MigrateOnStart(lc fx.Lifecycle, logger *zap.Logger) {
	dsn := "host=localhost port=5432 user=ecs password=secret dbname=ecs sslmode=disable"

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if dsn == "" {
				logger.Info("DATABASE_URL not set; skipping GORM migrations")
				return nil
			}
			logger.Info("running GORM migrations on start")
			return MigrateWithGorm(ctx, dsn, logger)
		},
		OnStop: func(ctx context.Context) error { return nil },
	})
}

// MigrateModule can be included in an FX app to enable migrations on startup.
var MigrateModule = fx.Invoke(MigrateOnStart)
