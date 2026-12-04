// Package config loads application configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/joho/godotenv"
)

const defaultPort = "8080"

// Config holds the runtime configuration for the API.
type Config struct {
	Port       string
	MongoURI   string
	MongoDB    string
	RedisURL   string
	JWTSecret  string
	CORSOrigin string
}

// Load reads configuration from a local .env file when present, then from
// environment variables. Required values are validated so misconfiguration
// fails at startup rather than on the first request.
func Load() (Config, error) {
	if err := loadDotEnv(); err != nil {
		return Config{}, err
	}

	cfg := Config{
		Port:       envOrDefault("PORT", defaultPort),
		MongoURI:   os.Getenv("MONGO_URI"),
		MongoDB:    os.Getenv("MONGO_DB"),
		RedisURL:   os.Getenv("REDIS_URL"),
		JWTSecret:  os.Getenv("JWT_SECRET"),
		CORSOrigin: os.Getenv("CORS_ORIGIN"),
	}

	var missing []string
	for name, value := range map[string]string{
		"MONGO_URI":   cfg.MongoURI,
		"MONGO_DB":    cfg.MongoDB,
		"REDIS_URL":   cfg.RedisURL,
		"JWT_SECRET":  cfg.JWTSecret,
		"CORS_ORIGIN": cfg.CORSOrigin,
	} {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		// Sort for a stable, readable error message.
		sort.Strings(missing)
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}

// loadDotEnv loads a .env file when one exists. Variables already set in the
// environment take precedence.
func loadDotEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	return nil
}

// envOrDefault returns the value of key, or fallback when it is unset or empty.
func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
