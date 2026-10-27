package middleware

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/talooyweka-source/goledger/internal/services"
)

// AuthRequired is a middleware that validates JWT tokens
// It protects routes by ensuring only authenticated users can access them
func AuthRequired(authService *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. Get the Authorization header from the request
		// Format: "Bearer <token>"
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Authorization header required",
			})
			c.Abort() // Stop further processing
			return
		}

		// 2. Extract the token from the header
		// Split by space: ["Bearer", "token"]
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid authorization format. Use Bearer token",
			})
			c.Abort()
			return
		}

		tokenString := parts[1]

		// 3. Validate the token using the auth service
		userID, err := authService.ValidateToken(tokenString)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or expired token",
			})
			c.Abort()
			return
		}

		// 4. Store the user ID in the request context
		// This allows downstream handlers to know which user is making the request
		c.Set("user_id", userID)

		// 5. Continue to the next handler
		c.Next()
	}
}

// CORSMiddleware handles Cross-Origin Resource Sharing for browser clients.
//
// The single-page app is served from the same origin, so no CORS headers are
// sent unless CORS_ORIGIN names an allowed origin explicitly.
func CORSMiddleware() gin.HandlerFunc {
	allowedOrigin := strings.TrimSpace(os.Getenv("CORS_ORIGIN"))

	return func(c *gin.Context) {
		if allowedOrigin != "" {
			c.Writer.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			c.Writer.Header().Set("Vary", "Origin")
			c.Writer.Header().Set("Access-Control-Allow-Headers",
				"Content-Type, Accept, Authorization, X-Requested-With")
			c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		}

		// Handle preflight requests (OPTIONS method)
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
