// Package httpx contains shared HTTP response helpers.
package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// UserIDContextKey is the Gin context key holding the authenticated user ID.
const UserIDContextKey = "userID"

// ErrorDetail is the machine-readable part of an API error.
type ErrorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// ErrorResponse is the consistent JSON envelope for API errors.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// RespondError writes a JSON error response.
func RespondError(c *gin.Context, status int, code, message string) {
	c.JSON(status, ErrorResponse{Error: ErrorDetail{Code: code, Message: message}})
}

// RespondValidationError writes a 400 response with per-field details.
func RespondValidationError(c *gin.Context, fields map[string]string) {
	c.JSON(http.StatusBadRequest, ErrorResponse{Error: ErrorDetail{
		Code:    "validation_error",
		Message: "invalid input",
		Fields:  fields,
	}})
}
