package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/services"
)

// AuthRequired validates a Bearer token and stores the user ID in the Gin
// context under httpx.UserIDContextKey.
func AuthRequired(tokens *services.TokenService) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortUnauthorized(c)
			return
		}

		userID, err := tokens.Parse(token)
		if err != nil {
			abortUnauthorized(c)
			return
		}

		c.Set(httpx.UserIDContextKey, userID)
		c.Next()
	}
}

// OptionalAuth attaches a user ID when a valid Bearer token is present, but
// allows requests without one. A token that is present but invalid is rejected
// rather than silently treated as an anonymous request.
func OptionalAuth(tokens *services.TokenService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.TrimSpace(c.GetHeader("Authorization")) == "" {
			c.Next()
			return
		}

		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortUnauthorized(c)
			return
		}

		userID, err := tokens.Parse(token)
		if err != nil {
			abortUnauthorized(c)
			return
		}

		c.Set(httpx.UserIDContextKey, userID)
		c.Next()
	}
}

// bearerToken extracts the token from an "Authorization: Bearer <token>"
// header. The scheme is case-insensitive per the HTTP authentication spec.
func bearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	token = strings.TrimSpace(token)
	if token == "" || strings.Contains(token, " ") {
		return "", false
	}
	return token, true
}

func abortUnauthorized(c *gin.Context) {
	c.Abort()
	httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
}
