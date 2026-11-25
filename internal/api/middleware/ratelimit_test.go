package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/talooyweka-source/goledger/internal/security"
)

func TestRateLimitReturnsServiceUnavailableForNilLimiter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimit(nil))
	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", response.Code)
	}
}

func TestRateLimitReturnsTooManyRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)

	limiter, err := security.NewLimiter(1, time.Minute, 100, nil)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.Use(RateLimit(limiter))
	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	for i := 1; i <= 2; i++ {
		request := httptest.NewRequest(http.MethodGet, "/test", nil)
		request.RemoteAddr = "192.0.2.1:1234"

		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if i == 1 && response.Code != http.StatusOK {
			t.Fatalf("first request: expected 200, got %d", response.Code)
		}

		if i == 2 {
			if response.Code != http.StatusTooManyRequests {
				t.Fatalf("second request: expected 429, got %d", response.Code)
			}

			if response.Header().Get("Retry-After") == "" {
				t.Fatal("expected Retry-After header")
			}
		}
	}
}

func TestRateLimitReturnsServiceUnavailableAtCapacity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	limiter, err := security.NewLimiter(10, time.Minute, 1, nil)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.Use(RateLimit(limiter))
	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	firstRequest := httptest.NewRequest(http.MethodGet, "/test", nil)
	firstRequest.RemoteAddr = "192.0.2.1:1234"

	firstResponse := httptest.NewRecorder()
	router.ServeHTTP(firstResponse, firstRequest)

	secondRequest := httptest.NewRequest(http.MethodGet, "/test", nil)
	secondRequest.RemoteAddr = "192.0.2.2:1234"

	secondResponse := httptest.NewRecorder()
	router.ServeHTTP(secondResponse, secondRequest)

	if secondResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", secondResponse.Code)
	}
}
