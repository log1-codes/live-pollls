package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"live-poll/backend/internal/db"
)

const healthCheckTimeout = 3 * time.Second

// HealthHandler reports whether the API's backing services are reachable.
type HealthHandler struct {
	mongo *mongo.Client
	redis *redis.Client
}

// NewHealthHandler constructs a HealthHandler with the given clients.
func NewHealthHandler(mongoClient *mongo.Client, redisClient *redis.Client) *HealthHandler {
	return &HealthHandler{mongo: mongoClient, redis: redisClient}
}

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

// Check pings MongoDB and Redis concurrently and returns 503 when either is
// unavailable. Internal error details are logged server-side, not returned.
func (h *HealthHandler) Check(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), healthCheckTimeout)
	defer cancel()

	type result struct {
		name string
		err  error
	}
	results := make(chan result, 2)

	go func() { results <- result{name: "mongodb", err: db.PingMongo(ctx, h.mongo)} }()
	go func() { results <- result{name: "redis", err: db.PingRedis(ctx, h.redis)} }()

	checks := map[string]string{
		"mongodb": "ok",
		"redis":   "ok",
	}
	status := http.StatusOK

	for range 2 {
		check := <-results
		if check.err != nil {
			log.Printf("health check: %s unavailable: %v", check.name, check.err)
			checks[check.name] = "down"
			status = http.StatusServiceUnavailable
		}
	}

	response := healthResponse{Status: "ok", Checks: checks}
	if status != http.StatusOK {
		response.Status = "degraded"
	}

	c.JSON(status, response)
}
