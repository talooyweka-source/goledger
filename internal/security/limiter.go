package security

import (
	"errors"
	"sync"
	"time"
)

// ErrInvalidConfig identifies invalid rate limiter configuration.
var ErrInvalidConfig = errors.New("invalid rate limiter configuration")

// windowEntry stores the request count and start time for one client.
type windowEntry struct {
	count     int
	startedAt time.Time
}

// Limiter controls how many requests a client can make within a time window.
type Limiter struct {
	mu         sync.Mutex
	entries    map[string]windowEntry
	limit      int
	window     time.Duration
	maxEntries int
	now        func() time.Time
}

// NewLimiter creates a new fixed-window rate limiter.
func NewLimiter(
	limit int,
	window time.Duration,
	maxEntries int,
	clock func() time.Time,
) (*Limiter, error) {

	// Reject invalid configuration.
	if limit <= 0 || window <= 0 || maxEntries <= 0 {
		return nil, ErrInvalidConfig
	}

	// Use the real clock when no test clock is provided.
	if clock == nil {
		clock = time.Now
	}

	return &Limiter{
		entries:    make(map[string]windowEntry),
		limit:      limit,
		window:     window,
		maxEntries: maxEntries,
		now:        clock,
	}, nil
}

// Allow determines whether a client can make another request.
func (l *Limiter) Allow(key string) (bool, time.Duration) {

	// Reject an empty client identifier.
	if key == "" {
		return false, 0
	}

	// Get the current time.
	now := l.now()

	// Protect shared data from concurrent requests.
	l.mu.Lock()
	defer l.mu.Unlock()

	// Check whether this client already has a record.
	entry, exists := l.entries[key]

	if exists {

		// Calculate when the client's current window expires.
		expiresAt := entry.startedAt.Add(l.window)

		// Check whether the existing window is still active.
		if now.Before(expiresAt) {

			// Reject requests after the configured limit.
			if entry.count >= l.limit {
				return false, expiresAt.Sub(now)
			}

			// Count this permitted request.
			entry.count++

			// Save the updated record.
			l.entries[key] = entry

			return true, 0
		}

		// The old window expired. Start a new window.
		l.entries[key] = windowEntry{
			count:     1,
			startedAt: now,
		}

		return true, 0
	}

	// Before rejecting a new client, clean expired records.
	if len(l.entries) >= l.maxEntries {

		for client, record := range l.entries {

			// Remove records whose windows have expired.
			if !now.Before(record.startedAt.Add(l.window)) {
				delete(l.entries, client)
			}
		}
	}

	// Never exceed the configured memory capacity.
	if len(l.entries) >= l.maxEntries {
		return false, 0
	}

	// Register the new client.
	l.entries[key] = windowEntry{
		count:     1,
		startedAt: now,
	}

	return true, 0
}
