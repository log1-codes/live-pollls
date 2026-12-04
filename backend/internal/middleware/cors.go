package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	allowMethods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	allowHeaders = "Authorization, Content-Type, X-Voter-ID"
	maxAge       = "86400"
)

// CORS restricts cross-origin requests to the origins configured in
// CORS_ORIGIN. Multiple origins may be provided as a comma-separated list.
func CORS(corsOrigin string) gin.HandlerFunc {
	allowedOrigins := make(map[string]struct{})
	allowAll := false

	for _, origin := range strings.Split(corsOrigin, ",") {
		origin = strings.TrimSpace(origin)
		switch {
		case origin == "*":
			allowAll = true
		case origin != "":
			allowedOrigins[origin] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		// Responses depend on the request origin, so shared caches must key on
		// it even when the origin is not allowed.
		if !allowAll {
			c.Header("Vary", "Origin")
		}

		origin := c.GetHeader("Origin")
		if origin != "" {
			_, allowed := allowedOrigins[origin]
			switch {
			case allowAll:
				c.Header("Access-Control-Allow-Origin", "*")
			case allowed:
				c.Header("Access-Control-Allow-Origin", origin)
			}

			if allowAll || allowed {
				c.Header("Access-Control-Allow-Methods", allowMethods)
				c.Header("Access-Control-Allow-Headers", allowHeaders)
				c.Header("Access-Control-Max-Age", maxAge)
			}
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
