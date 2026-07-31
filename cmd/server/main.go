package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/talooyweka-source/goledger/internal/api/routes"
	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/database"
)

func main() {
	// 1. Load environment variables from .env file
	// This allows us to configure the app without changing code
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️  No .env file found, using environment variables")
	}

	// 2. Connect to the database
	// This establishes a connection to PostgreSQL
	if err := database.Connect(); err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}

	// 3. Run database migrations
	// This creates/updates database tables based on our models
	if err := database.Migrate(
		&models.User{},
		&models.Account{},
		&models.Transaction{},
		&models.Entry{},
	); err != nil {
		log.Fatalf("❌ Failed to migrate database: %v", err)
	}

	// 4. Setup the HTTP router with all routes
	router := routes.SetupRouter(database.DB)

	// 5. Configure the HTTP server
	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = "8080" // Default port
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,  // Maximum time to read request
		WriteTimeout: 15 * time.Second,  // Maximum time to write response
		IdleTimeout:  60 * time.Second,  // Maximum time to keep idle connections
	}

	// 6. Start the server in a goroutine
	// This allows us to handle graceful shutdown
	go func() {
		log.Printf("🚀 Goledger server starting on http://localhost:%s", port)
		log.Printf("📊 Health check: http://localhost:%s/health", port)
		log.Printf("📝 API version: v1")
		log.Printf("🔐 Auth required for protected endpoints")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ Failed to start server: %v", err)
		}
	}()

	// 7. Graceful shutdown
	// Wait for interrupt signal (Ctrl+C or SIGTERM)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("🔄 Shutting down server...")

	// Give the server up to 10 seconds to finish existing requests
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("❌ Server forced to shutdown: %v", err)
	}

	log.Println("✅ Server exited gracefully")
}
