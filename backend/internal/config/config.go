// Package config loads application configuration from the environment.
package config

import "os"

const defaultPort = "8080"

// Config holds the runtime configuration for the API.
type Config struct {
	Port string
}

// Load reads configuration from environment variables, applying defaults for
// optional values.
func Load() Config {
	return Config{
		Port: envOrDefault("PORT", defaultPort),
	}
}

// envOrDefault returns the value of key, or fallback when it is unset or empty.
func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
