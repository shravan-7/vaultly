package router

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/config"
)

// Setup configures all routes for the API server. trustedProxies is the list of
// IPs/CIDRs allowed to set X-Forwarded-For (loopback-only by default); a bad
// entry fails fast here rather than silently trusting no one — or everyone.
// corsAllowedOrigins is the allowlist the CORS middleware enforces (localhost
// dev origins by default). appEnv selects the Gin run mode (debug in
// development, release in staging/production).
func Setup(healthHandler *handler.HealthHandler, userHandler *handler.UserHandler, authMiddleware *middleware.AuthMiddleware, trustedProxies, corsAllowedOrigins []string, appEnv string) (*gin.Engine, error) {
	// Set the Gin run mode from the environment: debug in development (verbose
	// routing logs), release in staging/production.
	if appEnv == config.AppEnvDevelopment {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()

	// Trust only the configured proxies to set X-Forwarded-For, so ClientIP
	// resolves the real client behind a reverse proxy without accepting a
	// spoofed header from anyone. Loopback-only by default (ADR-020).
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	// Middleware
	router.Use(gin.Recovery())
	router.Use(gin.Logger())
	router.Use(middleware.CORS(corsAllowedOrigins))

	// Health endpoints (no auth required): /healthz is a dependency-free liveness
	// probe; /readyz pings the datastore and withholds traffic when it is down.
	router.GET("/healthz", healthHandler.GetHealth)
	router.GET("/readyz", healthHandler.GetReady)

	// API v1 routes
	v1 := router.Group("/api/v1")
	{
		// Auth routes (no auth required for login/register/refresh)
		auth := v1.Group("/auth")
		auth.POST("/register", userHandler.Register)
		auth.POST("/login", userHandler.Login)
		auth.POST("/refresh", userHandler.Refresh)
		auth.POST("/logout", userHandler.Logout)

		// Password reset routes (no auth required)
		auth.POST("/password-reset/request", userHandler.RequestPasswordReset)
		auth.POST("/password-reset/confirm", userHandler.ResetPassword)

		// Email verification routes (no auth required)
		auth.POST("/email-verification/request", userHandler.RequestEmailVerification)
		auth.POST("/verify-email", userHandler.VerifyEmail)

		// Protected routes (auth required)
		protected := v1.Group("")
		protected.Use(authMiddleware.RequireAuth())
		protected.GET("/users/me", userHandler.GetMe)

		// Ping endpoint for testing
		v1.GET("/ping", func(c *gin.Context) {
			c.JSON(200, gin.H{"message": "pong"})
		})
	}

	return router, nil
}
