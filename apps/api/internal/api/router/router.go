package router

import (
	"github.com/gin-gonic/gin"

	"github.com/shravan-7/vaultly/internal/api/handler"
)

// Setup configures all routes for the API server
func Setup(healthHandler *handler.HealthHandler, userHandler *handler.UserHandler) *gin.Engine {
	// Set Gin mode based on environment
	gin.SetMode(gin.ReleaseMode)

	router := gin.New()

	// Middleware
	router.Use(gin.Recovery())
	router.Use(gin.Logger())

	// Health check endpoint
	router.GET("/healthz", healthHandler.GetHealth)

	// API v1 routes
	v1 := router.Group("/api/v1")
	{
		// Auth routes
		auth := v1.Group("/auth")
		{
			auth.POST("/register", userHandler.Register)
			auth.POST("/login", userHandler.Login)
			auth.POST("/refresh", userHandler.Refresh)
		}

		// Ping endpoint for testing
		v1.GET("/ping", func(c *gin.Context) {
			c.JSON(200, gin.H{"message": "pong"})
		})
	}

	return router
}
