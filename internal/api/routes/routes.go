package routes

import (
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/api/handlers"
	"github.com/talooyweka-source/goledger/internal/api/middleware"
	"github.com/talooyweka-source/goledger/internal/security"
	"github.com/talooyweka-source/goledger/internal/services"
	"github.com/talooyweka-source/goledger/web"
)

// SetupRouter configures all routes for the application
// This is the main routing configuration function
func SetupRouter(db *gorm.DB, trustedProxies []string) (*gin.Engine, error) {
	loginLimiter, err := security.NewLimiter(
		20,
		time.Minute,
		100_000,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create login rate limiter: %w", err)
	}

	registerLimiter, err := security.NewLimiter(
		5,
		time.Hour,
		100_000,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create registration rate limiter: %w", err)
	}

	// Create a new Gin router with default middleware.
	router := gin.Default()

	// Trust only explicitly configured reverse proxies.
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	// Add CORS and browser hardening middleware globally
	router.Use(middleware.CORSMiddleware())
	router.Use(middleware.SecurityHeaders())
	router.Use(middleware.BodyLimit(1 << 20))

	// Initialize services (dependency injection)
	authService := services.NewAuthService(db)
	accountService := services.NewAccountService(db)
	transactionService := services.NewTransactionService(db)
	reportService := services.NewReportService(db)

	// Initialize handlers
	authHandler := handlers.NewAuthHandler(authService)
	accountHandler := handlers.NewAccountHandler(accountService)
	transactionHandler := handlers.NewTransactionHandler(transactionService)
	reportHandler := handlers.NewReportHandler(reportService)

	// Serve the embedded single-page frontend.
	staticContent := web.FS()
	staticServer := http.FileServer(http.FS(staticContent))

	router.GET("/", func(c *gin.Context) {
		serveIndex(c, staticContent)
	})

	router.GET("/static/*filepath", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=3600")
		c.Request.URL.Path = strings.TrimPrefix(c.Request.URL.Path, "/static")
		staticServer.ServeHTTP(c.Writer, c.Request)
	})

	// Unknown frontend paths fall back to the app shell; unknown API paths stay JSON.
	router.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Not found",
			})
			return
		}

		serveIndex(c, staticContent)
	})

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
			auth.POST("/register",
				middleware.RateLimit(registerLimiter),
				authHandler.Register,
			)

			auth.POST("/login",
				middleware.RateLimit(loginLimiter),
				authHandler.Login,
			)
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
				accounts.PUT("/:id", accountHandler.Update)
				accounts.DELETE("/:id", accountHandler.Delete)
			}

			// Transaction routes
			transactions := protected.Group("/transactions")
			{
				transactions.POST("/", transactionHandler.Create)
				transactions.GET("/", transactionHandler.GetUserTransactions)
				transactions.GET("/:id", transactionHandler.GetTransaction)
				transactions.POST("/:id/reverse", transactionHandler.Reverse)
			}

			// Financial report routes
			reports := protected.Group("/reports")
			{
				reports.GET("/trial-balance", reportHandler.TrialBalance)
				reports.GET("/income-statement", reportHandler.IncomeStatement)
			}
		}
	}

	return router, nil
}

// serveIndex writes the embedded application shell.
func serveIndex(c *gin.Context, files fs.FS) {
	content, err := fs.ReadFile(files, "index.html")
	if err != nil {
		c.String(http.StatusInternalServerError, "frontend is not available")
		return
	}

	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
}
