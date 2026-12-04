package handlers

import (
	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
)

// authenticatedUserID returns the user ID placed in the context by AuthRequired.
func authenticatedUserID(c *gin.Context) (string, bool) {
	value, exists := c.Get(httpx.UserIDContextKey)
	userID, ok := value.(string)
	if !exists || !ok || userID == "" {
		return "", false
	}
	return userID, true
}
