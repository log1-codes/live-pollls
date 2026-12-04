package db

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const rateLimitKeyPrefix = "ratelimit:"

// rateLimitScript increments a fixed-window counter and sets its expiry on the
// first request. Increment and expiry are one atomic operation, so a crash
// between INCR and EXPIRE cannot leave a counter that never resets.
var rateLimitScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return current
`)

// RateLimiter implements fixed-window rate limiting backed by Redis.
type RateLimiter struct {
	client *redis.Client
}

// NewRateLimiter creates a Redis-backed rate limiter.
func NewRateLimiter(client *redis.Client) *RateLimiter {
	return &RateLimiter{client: client}
}

// Allow records one request for key and reports whether it is within limit for
// the current window.
func (l *RateLimiter) Allow(ctx context.Context, key string, limit int64, window time.Duration) (bool, error) {
	count, err := rateLimitScript.Run(
		ctx,
		l.client,
		[]string{rateLimitKeyPrefix + key},
		window.Milliseconds(),
	).Int64()
	if err != nil {
		return false, fmt.Errorf("rate limit: %w", err)
	}
	return count <= limit, nil
}
