package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/shravan/vaultly/internal/config"
	"github.com/shravan/vaultly/pkg/logger"
	"go.uber.org/zap"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	if err := logger.Initialize(&logger.Config{
		Environment: cfg.AppEnv,
		Level:       "info",
	}); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.Info("starting vaultly worker",
		zap.String("env", cfg.AppEnv),
	)

	// TODO: Setup asynq worker and cron scheduler
	// This will be implemented in Milestone 8

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("worker shutting down...")
}
