package middleware

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/talooyweka-source/goledger/internal/security"
)

func RateLimit(limiter *security.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "Service temporarily unavailable",
			})
			return
		}

		clientIP := c.ClientIP()

		allowed, retryAfter := limiter.Allow(clientIP)

		if !allowed {
			if retryAfter <= 0 {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
					"error": "Service temporarily unavailable",
				})
				return
			}

			retrySeconds := int(math.Ceil(retryAfter.Seconds()))

			c.Header("Retry-After", strconv.Itoa(retrySeconds))

			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Too many requests. Please try again later.",
			})
			return
		}

		c.Next()
	}
}
