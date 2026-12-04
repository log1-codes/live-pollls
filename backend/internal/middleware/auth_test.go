package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/services"
)

func TestOptionalAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tokens := services.NewTokenService("test-secret-at-least-32-characters")
	token, err := tokens.Issue("user-123")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	router := gin.New()
	router.POST("/vote", OptionalAuth(tokens), func(c *gin.Context) {
		userID, _ := c.Get(httpx.UserIDContextKey)
		c.JSON(http.StatusOK, gin.H{"userID": userID})
	})

	tests := []struct {
		name       string
		header     string
		wantStatus int
		wantUserID string
	}{
		{name: "no token", header: "", wantStatus: http.StatusOK},
		{name: "valid token", header: "Bearer " + token, wantStatus: http.StatusOK, wantUserID: "user-123"},
		{name: "invalid token", header: "Bearer not-a-token", wantStatus: http.StatusUnauthorized},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/vote", nil)
			if test.header != "" {
				request.Header.Set("Authorization", test.header)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			if test.wantStatus != http.StatusOK {
				return
			}

			var body struct {
				UserID string `json:"userID"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.UserID != test.wantUserID {
				t.Errorf("userID = %q, want %q", body.UserID, test.wantUserID)
			}
		})
	}
}

func TestAuthRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tokens := services.NewTokenService("test-secret-at-least-32-characters")
	token, err := tokens.Issue("user-123")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	router := gin.New()
	router.GET("/protected", AuthRequired(tokens), func(c *gin.Context) {
		userID, _ := c.Get(httpx.UserIDContextKey)
		c.JSON(http.StatusOK, gin.H{"userID": userID})
	})

	tests := []struct {
		name       string
		header     string
		wantStatus int
	}{
		{name: "valid token", header: "Bearer " + token, wantStatus: http.StatusOK},
		{name: "case-insensitive scheme", header: "bearer " + token, wantStatus: http.StatusOK},
		{name: "missing header", header: "", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", header: "Basic " + token, wantStatus: http.StatusUnauthorized},
		{name: "invalid token", header: "Bearer not-a-token", wantStatus: http.StatusUnauthorized},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if test.header != "" {
				request.Header.Set("Authorization", test.header)
			}
			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}

			if test.wantStatus == http.StatusOK {
				var body struct {
					UserID string `json:"userID"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if body.UserID != "user-123" {
					t.Errorf("userID = %q, want %q", body.UserID, "user-123")
				}
				return
			}

			var body httpx.ErrorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Error.Code != "unauthorized" {
				t.Errorf("error code = %q, want %q", body.Error.Code, "unauthorized")
			}
		})
	}
}
