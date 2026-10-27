// Package app wires configuration, storage and the HTTP server together.
//
// It is the single implementation behind every entrypoint: cmd/server and the
// module root both call Run, so there is exactly one way the application boots.
package app

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"github.com/talooyweka-source/goledger/internal/api/routes"
	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/database"
)

// Run boots the application and blocks until it receives SIGINT or SIGTERM.
func Run() {
	// Load environment variables from the .env file.
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; using environment variables")
	}

	// Fail fast on missing security configuration instead of at first login.
	if os.Getenv("JWT_SECRET") == "" {
		log.Fatal("JWT_SECRET must be set")
	}

	// Default to Gin's release mode unless the operator asks for debug output.
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Establish a database connection.
	if err := database.Connect(); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Apply database schema migrations.
	if err := database.Migrate(
		&models.User{},
		&models.Account{},
		&models.Transaction{},
		&models.Entry{},
	); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	// Register HTTP routes and middleware.
	router := routes.SetupRouter(database.DB)

	// Configure the HTTP server.
	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start the HTTP server in a separate goroutine.
	go func() {
		log.Printf("GoLedger server starting on port %s", port)
		log.Printf("Health check endpoint: http://localhost:%s/health", port)
		log.Println("API version: v1")
		log.Println("Protected endpoints require authentication")

		if err := server.ListenAndServe(); err != nil &&
			err != http.ErrServerClosed {
			log.Printf("Failed to start server: %v", err)
		}
	}()

	// Wait for an interrupt or termination signal.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	<-quit

	log.Println("Shutting down server")

	// Allow active requests up to 10 seconds to complete.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Graceful shutdown failed: %v", err)

		if closeErr := server.Close(); closeErr != nil {
			log.Printf("Failed to close server: %v", closeErr)
		}
	}

	log.Println("Server shutdown complete")
}
