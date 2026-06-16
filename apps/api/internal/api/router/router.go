package router

import (
	"github.com/gin-gonic/gin"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// Setup configures all routes for the API server
func Setup(healthHandler *handler.HealthHandler, userHandler *handler.UserHandler, authMiddleware *middleware.AuthMiddleware) *gin.Engine {
	// Set Gin mode based on environment
	gin.SetMode(gin.ReleaseMode)

	router := gin.New()

	// Middleware
	router.Use(gin.Recovery())
	router.Use(gin.Logger())
	router.Use(middleware.CORS())

	// Health check endpoint (no auth required)
	router.GET("/healthz", healthHandler.GetHealth)

	// API v1 routes
	v1 := router.Group("/api/v1")
	{
		// Auth routes (no auth required for login/register/refresh)
		auth := v1.Group("/auth")
		{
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
		}

		// Protected routes (auth required)
		protected := v1.Group("")
		protected.Use(authMiddleware.RequireAuth())
		{
			protected.GET("/users/me", userHandler.GetMe)
		}

		// Ping endpoint for testing
		v1.GET("/ping", func(c *gin.Context) {
			c.JSON(200, gin.H{"message": "pong"})
		})
	}

	return router
}
