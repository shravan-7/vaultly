package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/pkg/logger"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize the root *zap.Logger (no package global — the caller owns it).
	// Named zapLog to mirror cmd/api (gocritic reads a `log` var's Fatal as
	// stdlib log.Fatal).
	zapLog, _, err := logger.Initialize(&logger.Config{
		Environment: cfg.AppEnv,
		Level:       "info",
		Color:       logger.ShouldColor(cfg.IsProduction()),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync(zapLog)

	zapLog.Info("starting vaultly worker",
		zap.String("env", cfg.AppEnv),
	)

	// TODO: Setup asynq worker and cron scheduler
	// This will be implemented in Milestone 8

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	zapLog.Info("worker shutting down...")
}
