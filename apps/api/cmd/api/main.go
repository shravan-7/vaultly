package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/api/router"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/logger"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	if err = logger.Initialize(&logger.Config{
		Environment: cfg.AppEnv,
		Level:       "info",
	}); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.Info("starting vaultly api",
		zap.String("env", cfg.AppEnv),
		zap.Int("port", cfg.AppPort),
	)

	// Create database connection pool
	db, err := database.NewPool(
		context.Background(),
		cfg.DatabaseURL,
		cfg.DatabaseMaxOpenConns,
		cfg.DatabaseMaxIdleConns,
		time.Duration(cfg.DatabaseConnMaxLifetime)*time.Minute,
	)
	if err != nil {
		logger.Fatal("failed to connect to database", zap.Error(err))
	}
	defer db.Close()

	logger.Info("database connection established")

	// Wire up dependencies: Database → Stores → Services → Handler.
	// The old single UserRepository is split into three narrow stores; refresh
	// token lifecycle (rotation + replay detection) lives in its own service.
	userStore := postgres.NewUserStore(db)
	refreshTokenStore := postgres.NewRefreshTokenStore(db)
	singleUseTokenStore := postgres.NewSingleUseTokenStore(db)
	refreshService := service.NewRefreshTokenService(refreshTokenStore, postgres.NewTransactor(db))

	userService := service.NewUserService(userStore, singleUseTokenStore, refreshService, newPasswordHasher(cfg))

	// Initialize JWT manager for token generation
	jwtManager, err := jwt.NewManager(cfg)
	if err != nil {
		logger.Fatal("failed to initialize JWT manager", zap.Error(err))
	}

	// Setup handlers
	healthHandler := handler.NewHealthHandler()
	userHandler := handler.NewUserHandler(userService, refreshService, jwtManager, cfg)
	authMiddleware := middleware.NewAuthMiddleware(jwtManager)

	// Setup router
	r := router.Setup(healthHandler, userHandler, authMiddleware)

	// Create HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.AppPort),
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		logger.Info("server listening", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("server failed to start", zap.Error(err))
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("server forced to shutdown", zap.Error(err))
	}

	logger.Info("server exited")
}

// newPasswordHasher builds the Argon2id password hasher from config-driven
// cost parameters (OWASP defaults via config). Salt and key lengths are fixed
// and not exposed. See ADR-018.
func newPasswordHasher(cfg *config.Config) *password.Hasher {
	return password.NewHasher(password.Params{
		Memory:      uint32(cfg.Argon2MemoryKiB),  //nolint:gosec // G115: operator-set cost; bounded value, overflow non-crashing.
		Iterations:  uint32(cfg.Argon2Iterations), //nolint:gosec // G115: operator-set cost; bounded value, overflow non-crashing.
		Parallelism: uint8(cfg.Argon2Parallelism), //nolint:gosec // G115: operator-set thread count; bounded value, overflow non-crashing.
		SaltLength:  password.DefaultParams().SaltLength,
		KeyLength:   password.DefaultParams().KeyLength,
	})
}
