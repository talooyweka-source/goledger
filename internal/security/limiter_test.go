package security

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewLimiterRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		limit  int
		window time.Duration
		max    int
	}{
		{"zero limit", 0, time.Minute, 100},
		{"negative limit", -1, time.Minute, 100},
		{"zero window", 10, 0, 100},
		{"negative window", 10, -time.Second, 100},
		{"zero capacity", 10, time.Minute, 0},
		{"negative capacity", 10, time.Minute, -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewLimiter(tt.limit, tt.window, tt.max, nil)

			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("expected ErrInvalidConfig, got %v", err)
			}
		})
	}
}

func TestLimiterAllowsRequestsUpToLimit(t *testing.T) {
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

	clock := func() time.Time {
		return now
	}

	limiter, err := NewLimiter(3, time.Minute, 100, clock)
	if err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= 3; i++ {
		allowed, retryAfter := limiter.Allow("192.0.2.1")

		if !allowed {
			t.Fatalf("request %d should have been allowed", i)
		}

		if retryAfter != 0 {
			t.Fatalf("expected zero retry time, got %v", retryAfter)
		}
	}
}

func TestLimiterRejectsRequestsAboveLimit(t *testing.T) {
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

	clock := func() time.Time {
		return now
	}

	limiter, err := NewLimiter(2, time.Minute, 100, clock)
	if err != nil {
		t.Fatal(err)
	}

	limiter.Allow("192.0.2.1")
	limiter.Allow("192.0.2.1")

	allowed, retryAfter := limiter.Allow("192.0.2.1")

	if allowed {
		t.Fatal("request above the limit should be rejected")
	}

	if retryAfter != time.Minute {
		t.Fatalf("expected retry time of 1 minute, got %v", retryAfter)
	}
}

func TestLimiterKeepsClientsIndependent(t *testing.T) {
	limiter, err := NewLimiter(1, time.Minute, 100, nil)
	if err != nil {
		t.Fatal(err)
	}

	firstAllowed, _ := limiter.Allow("192.0.2.1")
	secondAllowed, _ := limiter.Allow("192.0.2.2")

	if !firstAllowed || !secondAllowed {
		t.Fatal("different clients should have independent limits")
	}

	againAllowed, _ := limiter.Allow("192.0.2.1")

	if againAllowed {
		t.Fatal("first client should have reached its limit")
	}
}

func TestLimiterResetsAfterWindowExpires(t *testing.T) {
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

	clock := func() time.Time {
		return now
	}

	limiter, err := NewLimiter(1, time.Minute, 100, clock)
	if err != nil {
		t.Fatal(err)
	}

	allowed, _ := limiter.Allow("192.0.2.1")
	if !allowed {
		t.Fatal("first request should be allowed")
	}

	allowed, _ = limiter.Allow("192.0.2.1")
	if allowed {
		t.Fatal("second request should be rejected")
	}

	// Move the fake clock forward by one minute.
	now = now.Add(time.Minute)

	allowed, _ = limiter.Allow("192.0.2.1")
	if !allowed {
		t.Fatal("request should be allowed after the window expires")
	}
}

func TestLimiterProtectsCapacity(t *testing.T) {
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

	clock := func() time.Time {
		return now
	}

	limiter, err := NewLimiter(10, time.Minute, 1, clock)
	if err != nil {
		t.Fatal(err)
	}

	allowed, _ := limiter.Allow("192.0.2.1")
	if !allowed {
		t.Fatal("first client should be allowed")
	}

	allowed, _ = limiter.Allow("192.0.2.2")
	if allowed {
		t.Fatal("new client should be rejected when capacity is full")
	}

	// Expire the first client's record.
	now = now.Add(time.Minute)

	allowed, _ = limiter.Allow("192.0.2.2")
	if !allowed {
		t.Fatal("new client should be allowed after expired records are cleaned up")
	}
}

func TestLimiterRejectsEmptyKey(t *testing.T) {
	limiter, err := NewLimiter(10, time.Minute, 100, nil)
	if err != nil {
		t.Fatal(err)
	}

	allowed, retryAfter := limiter.Allow("")

	if allowed {
		t.Fatal("empty client key should be rejected")
	}

	if retryAfter != 0 {
		t.Fatalf("expected zero retry time, got %v", retryAfter)
	}
}

func TestLimiterHandlesConcurrentRequests(t *testing.T) {
	limiter, err := NewLimiter(10, time.Minute, 100, nil)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var allowedCount atomic.Int64

	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			allowed, _ := limiter.Allow("192.0.2.1")
			if allowed {
				allowedCount.Add(1)
			}
		}()
	}

	wg.Wait()

	if got := allowedCount.Load(); got != 10 {
		t.Fatalf("expected exactly 10 allowed requests, got %d", got)
	}
}
