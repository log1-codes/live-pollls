package db

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// ConnectRedis creates a Redis client from a redis:// or rediss:// URL.
// redis.ParseURL enables TLS automatically for rediss:// URLs.
func ConnectRedis(rawURL string) (*redis.Client, error) {
	options, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	return redis.NewClient(options), nil
}

// PingRedis verifies that the configured Redis server is reachable.
func PingRedis(ctx context.Context, client *redis.Client) error {
	if err := client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}

// DisconnectRedis closes the client and releases its resources.
func DisconnectRedis(client *redis.Client) error {
	if err := client.Close(); err != nil {
		return fmt.Errorf("disconnect redis: %w", err)
	}
	return nil
}
