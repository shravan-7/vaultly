// Command reseal moves every secret version sealed with the legacy,
// secret-only binding to the version-bound one (ADR-038). Run it once after
// deploying the version-bound code: `make reseal-secrets`. It is idempotent
// and safe to run while the API is serving.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/logger"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		return 1
	}
	zapLog, _, err := logger.Initialize(&logger.Config{
		Environment: cfg.AppEnv,
		Level:       "info",
		Color:       logger.ShouldColor(cfg.IsProduction()),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		return 1
	}
	defer logger.Sync(zapLog)

	cipher, err := crypto.NewCipherFromHex(cfg.VaultMasterKey)
	if err != nil {
		zapLog.Error("invalid VAULT_MASTER_KEY", zap.Error(err))
		return 1
	}
	ctx := context.Background()
	db, err := database.NewPool(ctx, cfg.DatabaseURL, cfg.DatabaseMaxOpenConns,
		cfg.DatabaseMaxIdleConns, time.Duration(cfg.DatabaseConnMaxLifetime)*time.Minute)
	if err != nil {
		zapLog.Error("failed to connect to database", zap.Error(err))
		return 1
	}
	defer db.Close()

	reseal := service.NewSecretResealService(postgres.NewSecretResealStore(db), cipher, zapLog)
	n, err := reseal.ResealLegacy(ctx)
	if err != nil {
		zapLog.Error("reseal failed", zap.Int("resealed", n), zap.Error(err))
		return 1
	}
	left, err := reseal.CountLegacy(ctx)
	if err != nil {
		zapLog.Error("count legacy versions", zap.Error(err))
		return 1
	}
	zapLog.Info("reseal complete", zap.Int("resealed", n), zap.Int64("legacy_remaining", left))
	return 0
}
