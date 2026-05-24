package router

import (
	"github.com/gin-gonic/gin"

	"github.com/shravan-7/vaultly/internal/api/handler"
)

// Setup configures all routes for the API server
func Setup(healthHandler *handler.HealthHandler) *gin.Engine {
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
		// Routes will be added here in future milestones
		v1.GET("/ping", func(c *gin.Context) {
			c.JSON(200, gin.H{"message": "pong"})
		})
	}

	return router
}
