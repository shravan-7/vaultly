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

	// Wire up dependencies: Database → Stores → Services → Handler. The three
	// narrow stores, the refresh service, and the transactional user service are
	// assembled in newServices; a single Transactor serves every multi-write
	// operation — refresh-token rotation and the password-reset cascade (ADR-019).
	userService, refreshService := newServices(db, cfg)

	// Initialize JWT manager for token generation. newJWTManager narrows config
	// to just the fields the signer uses (see its doc comment).
	jwtManager, err := newJWTManager(cfg)
	if err != nil {
		logger.Fatal("failed to initialize JWT manager", zap.Error(err))
	}

	// Setup handlers
	healthHandler := handler.NewHealthHandler()
	userHandler := handler.NewUserHandler(userService, refreshService, jwtManager, cfg)
	authMiddleware := middleware.NewAuthMiddleware(jwtManager)

	// Setup router. Trusted-proxy configuration (loopback-only by default) fails
	// fast here — a malformed TRUSTED_PROXIES entry is a startup error, not a
	// silent trust-everyone / trust-no-one fallback. See ADR-020.
	r, err := router.Setup(healthHandler, userHandler, authMiddleware, cfg.TrustedProxies)
	if err != nil {
		logger.Fatal("failed to set up router", zap.Error(err))
	}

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

// newServices wires the three narrow stores into the refresh and user services
// over a single Transactor. The Transactor backs every multi-write operation:
// refresh-token rotation (ADR-017) and the transactional password-reset cascade
// (ADR-019).
func newServices(db *database.Pool, cfg *config.Config) (*service.UserService, *service.RefreshTokenService) {
	userStore := postgres.NewUserStore(db)
	refreshTokenStore := postgres.NewRefreshTokenStore(db)
	singleUseTokenStore := postgres.NewSingleUseTokenStore(db)
	transactor := postgres.NewTransactor(db)

	refreshService := service.NewRefreshTokenService(refreshTokenStore, transactor)
	userService := service.NewUserService(userStore, singleUseTokenStore, refreshService, newPasswordHasher(cfg), transactor)
	return userService, refreshService
}

// newJWTManager builds the JWT manager from config, handing it only the fields
// it uses — the RSA keypair, the issuer bound on both mint and validate, and
// the access-token TTL — rather than the whole *config.Config. The signer can
// therefore never reach unrelated secrets such as the vault master key or the
// database URL. Mirrors newPasswordHasher as the config→component seam.
func newJWTManager(cfg *config.Config) (*jwt.Manager, error) {
	return jwt.NewManager(jwt.ManagerConfig{
		PrivateKey: cfg.JWTPrivateKey,
		PublicKey:  cfg.JWTPublicKey,
		Issuer:     cfg.JWTIssuer,
		AccessTTL:  cfg.JWTAccessTTL,
	})
}

// newPasswordHasher builds the Argon2id password hasher from config-driven
// cost parameters (OWASP defaults via config). Salt and key lengths are fixed
// and not exposed. See ADR-018.
func newPasswordHasher(cfg *config.Config) *password.Hasher {
	// Salt and key lengths are fixed (not config-tunable); read them once from
	// the OWASP defaults instead of constructing DefaultParams twice.
	defaults := password.DefaultParams()
	return password.NewHasher(password.Params{
		Memory:      cfg.Argon2MemoryKiB,
		Iterations:  cfg.Argon2Iterations,
		Parallelism: cfg.Argon2Parallelism,
		SaltLength:  defaults.SaltLength,
		KeyLength:   defaults.KeyLength,
	})
}
