// Command server starts the live-poll API.
package main

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/config"
)

func main() {
	cfg := config.Load()

	router := gin.Default()

	// Infrastructure endpoints. Feature routes will be registered here.
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	log.Printf("API listening on :%s", cfg.Port)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
