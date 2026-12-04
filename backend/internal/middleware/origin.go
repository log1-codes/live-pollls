package middleware

import "strings"

// AllowedOrigin reports whether origin is allowed by the CORS_ORIGIN setting.
// The rules match the CORS middleware: "*" allows any origin, and a
// comma-separated list matches exact origins.
func AllowedOrigin(corsOrigin, origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}

	for _, allowed := range strings.Split(corsOrigin, ",") {
		allowed = strings.TrimSpace(allowed)
		if allowed == "*" || allowed == origin {
			return true
		}
	}
	return false
}
