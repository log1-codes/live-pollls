package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
)

// Recovery converts panics into the standard JSON error response instead of
// Gin's plain-text 500.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		log.Printf("panic recovered: %v\n%s", recovered, debug.Stack())
		c.Abort()
		httpx.RespondError(c, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
	})
}
