package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/api/handlers"
	"github.com/talooyweka-source/goledger/internal/api/middleware"
	"github.com/talooyweka-source/goledger/internal/services"
)

// SetupRouter configures all routes for the application
// This is the main routing configuration function
func SetupRouter(db *gorm.DB) *gin.Engine {
	// Create a new Gin router with default middleware (logger, recovery)
	router := gin.Default()

	// Add CORS middleware globally
	router.Use(middleware.CORSMiddleware())

	// Initialize services (dependency injection)
	authService := services.NewAuthService(db)
	accountService := services.NewAccountService(db)

	// Initialize handlers
	authHandler := handlers.NewAuthHandler(authService)
	accountHandler := handlers.NewAccountHandler(accountService)

	// Health check endpoint (useful for monitoring)
	// GET /health
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"message": "Goledger API is running",
			"version": "1.0.0",
		})
	})

	// API v1 routes group
	// All routes will be prefixed with /api/v1
	api := router.Group("/api/v1")
	{
		// Public routes (no authentication required)
		// These are accessible without a JWT token
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
		}

		// Protected routes (authentication required)
		// These routes require a valid JWT token
		protected := api.Group("/")
		protected.Use(middleware.AuthRequired(authService))
		{
			// Account routes
			accounts := protected.Group("/accounts")
			{
				accounts.POST("/", accountHandler.Create)
				accounts.GET("/", accountHandler.GetUserAccounts)
				accounts.GET("/:id", accountHandler.GetAccount)
				accounts.GET("/:id/balance", accountHandler.GetAccountBalance)
			}
		}
	}

	return router
}
