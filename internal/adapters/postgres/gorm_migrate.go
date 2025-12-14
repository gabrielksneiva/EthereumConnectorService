package postgres

import (
	"context"
	"time"

	"go.uber.org/zap"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TransactionGorm mirrors the transactions table used by the repository.
type TransactionGorm struct {
	ID        string         `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TxHash    string         `gorm:"type:text;uniqueIndex:idx_tx_hash"`
	ChainID   string         `gorm:"type:text"`
	From      string         `gorm:"type:text"`
	To        string         `gorm:"type:text"`
	Value     float64        `gorm:"type:numeric"`
	Nonce     int64          `gorm:"type:bigint"`
	GasLimit  int64          `gorm:"type:bigint"`
	GasPrice  float64        `gorm:"type:numeric"`
	RawTx     string         `gorm:"type:text"`
	Payload   datatypes.JSON `gorm:"type:jsonb"`
	Receipt   datatypes.JSON `gorm:"type:jsonb"`
	Status    string         `gorm:"type:text;index:idx_status"`
	Attempts  int            `gorm:"default:0"`
	CreatedAt time.Time      `gorm:"autoCreateTime"`
	UpdatedAt time.Time      `gorm:"autoUpdateTime"`
}

// TableName forces GORM to use the `transactions` table name (matches SQL used in repo).
func (TransactionGorm) TableName() string {
	return "transactions"
}

// MigrateWithGorm applies migrations using GORM's AutoMigrate and supplemental SQL
// It will enable pgcrypto (for gen_random_uuid) and create indexes used by the app.
func MigrateWithGorm(ctx context.Context, dsn string, logger *zap.Logger) error {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() {
		if cerr := sqlDB.Close(); cerr != nil {
			if logger != nil {
				logger.Warn("failed closing sql db", zap.Error(cerr))
			}
		}
	}()

	// Enable extension for UUID generation
	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS "pgcrypto";`).Error; err != nil {
		logger.Warn("failed enabling pgcrypto", zap.Error(err))
	}

	if err := db.AutoMigrate(&TransactionGorm{}); err != nil {
		return err
	}
	// Clean up any legacy empty-string tx_hash values so unique index creation won't fail
	if err := db.Exec(`UPDATE transactions SET tx_hash = NULL WHERE tx_hash = ''`).Error; err != nil {
		// non-fatal: log and continue
		if logger != nil {
			logger.Warn("failed cleaning empty tx_hash values", zap.Error(err))
		}
	}

	// Ensure indexes exist (AutoMigrate may create some, be explicit)
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_transactions_tx_hash ON transactions (tx_hash);`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_transactions_status ON transactions (status);`).Error; err != nil {
		return err
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_transactions_created_at ON transactions (created_at);`).Error; err != nil {
		return err
	}

	logger.Info("GORM migrations applied successfully")
	return nil
}
