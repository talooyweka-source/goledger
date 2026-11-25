// Package app wires configuration, storage and the HTTP server together.
//
// It is the single implementation behind every entrypoint: cmd/server and the
// module root both call Run, so there is exactly one way the application boots.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"github.com/talooyweka-source/goledger/internal/api/routes"
	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/database"
)

const (
	// defaultPort is used when SERVER_PORT is not set.
	defaultPort = "8080"

	// shutdownTimeout bounds how long active requests may take to finish.
	shutdownTimeout = 10 * time.Second
)

// trustedProxiesFromEnv reads the explicitly trusted proxy addresses.
// An empty setting means that no proxies are trusted.
func trustedProxiesFromEnv() ([]string, error) {
	value := os.Getenv("TRUSTED_PROXIES")

	if strings.TrimSpace(value) == "" {
		return nil, nil
	}

	parts := strings.Split(value, ",")
	proxies := make([]string, 0, len(parts))

	for _, part := range parts {
		proxy := strings.TrimSpace(part)

		if proxy == "" {
			return nil, errors.New(
				"TRUSTED_PROXIES contains an empty address",
			)
		}

		proxies = append(proxies, proxy)
	}

	return proxies, nil
}

// Run boots the application and blocks until it receives SIGINT or SIGTERM.
// It returns an error when startup fails or shutdown cannot complete cleanly,
// so the entrypoints can exit with a non-zero status.
func Run() error {
	// Load environment variables from the .env file.
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; using environment variables")
	}

	// Register signal handling before anything starts, so an early SIGINT or
	// SIGTERM is not missed while the listener and database are being set up.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return run(ctx)
}

// run starts the server and returns when ctx is cancelled or serving stops.
// It owns the database connection for its whole lifetime and always releases
// it, including on startup failures.
func run(ctx context.Context) (runErr error) {
	// Fail fast on missing security configuration instead of at first login.
	if os.Getenv("JWT_SECRET") == "" {
		return errors.New("JWT_SECRET must be set")
	}

	// Default to Gin's release mode unless the operator asks for debug output.
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Read trusted reverse proxy configuration before connecting to the database.
	trustedProxies, err := trustedProxiesFromEnv()
	if err != nil {
		return fmt.Errorf("read trusted proxies: %w", err)
	}

	// Establish a database connection.
	if err := database.Connect(); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	// Close the database connection on every return path to release resources,
	// including when startup aborts.
	defer func() {
		if err := database.Close(); err != nil {
			runErr = errors.Join(
				runErr,
				fmt.Errorf("close database: %w", err),
			)
		}
	}()

	// Apply database schema migrations.
	if err := database.Migrate(
		&models.User{},
		&models.Business{},
		&models.BusinessMembership{},
		&models.Account{},
		&models.Transaction{},
		&models.Entry{},
	); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	// Register HTTP routes and middleware.
	router, err := routes.SetupRouter(database.DB, trustedProxies)
	if err != nil {
		return fmt.Errorf("setup HTTP router: %w", err)
	}

	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = defaultPort
	}
	addr := ":" + port

	// Bind explicitly instead of letting ListenAndServe do it in the
	// background: an unavailable port must fail startup, not leave a live
	// process that never serves anything.
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Addr:         addr,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Serve in the background and report the outcome on a buffered channel, so
	// the goroutine can exit even when shutdown wins the select below.
	serveErr := make(chan error, 1)
	go func() {
		log.Printf("GoLedger server starting on port %s", port)
		log.Printf("Health check endpoint: http://localhost:%s/health", port)
		log.Println("API version: v1")
		log.Println("Protected endpoints require authentication")

		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}

	log.Println("Shutting down server")

	// Allow active requests up to shutdownTimeout to complete.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		// A request outlived the deadline; close it so the process can exit.
		if closeErr := server.Close(); closeErr != nil {
			return fmt.Errorf("shut down HTTP server: %w (forced close also failed: %v)", err, closeErr)
		}
		return fmt.Errorf("shut down HTTP server: %w", err)
	}

	log.Println("Server shutdown complete")
	return nil
}
