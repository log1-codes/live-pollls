package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/middleware"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

type memoryUserStore struct {
	byEmail map[string]*models.User
	byID    map[string]*models.User
}

func newMemoryUserStore() *memoryUserStore {
	return &memoryUserStore{
		byEmail: make(map[string]*models.User),
		byID:    make(map[string]*models.User),
	}
}

func (m *memoryUserStore) Create(_ context.Context, user *models.User) error {
	if _, exists := m.byEmail[user.Email]; exists {
		return models.ErrEmailTaken
	}
	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
	}
	m.byEmail[user.Email] = user
	m.byID[user.ID.Hex()] = user
	return nil
}

func (m *memoryUserStore) FindByEmail(_ context.Context, email string) (*models.User, error) {
	user, exists := m.byEmail[email]
	if !exists {
		return nil, models.ErrUserNotFound
	}
	return user, nil
}

func (m *memoryUserStore) FindByID(_ context.Context, id string) (*models.User, error) {
	user, exists := m.byID[id]
	if !exists {
		return nil, models.ErrUserNotFound
	}
	return user, nil
}

func newAuthTestRouter() (*gin.Engine, *services.TokenService) {
	tokens := services.NewTokenService("test-secret-at-least-32-characters")
	auth := services.NewAuthService(newMemoryUserStore(), tokens)
	handler := NewAuthHandler(auth)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/auth/signup", handler.Signup)
	router.POST("/api/auth/login", handler.Login)
	router.GET("/api/auth/me", middleware.AuthRequired(tokens), handler.Me)
	return router, tokens
}

func performJSONRequest(router *gin.Engine, method, path string, body any, token string) *httptest.ResponseRecorder {
	var requestBody bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&requestBody).Encode(body)
	}

	request := httptest.NewRequest(method, path, &requestBody)
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestAuthFlow(t *testing.T) {
	router, _ := newAuthTestRouter()

	signup := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "Alice",
		"email":    "Alice@Example.com",
		"password": "password123",
	}, "")
	if signup.Code != http.StatusCreated {
		t.Fatalf("signup status = %d, body = %s", signup.Code, signup.Body.String())
	}

	var signupBody struct {
		Token string `json:"token"`
		User  struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(signup.Body.Bytes(), &signupBody); err != nil {
		t.Fatalf("decode signup: %v", err)
	}
	if signupBody.Token == "" || signupBody.User.ID == "" {
		t.Fatal("signup response is missing token or user ID")
	}
	if signupBody.User.Email != "alice@example.com" {
		t.Errorf("signup email = %q, want normalized email", signupBody.User.Email)
	}

	me := performJSONRequest(router, http.MethodGet, "/api/auth/me", nil, signupBody.Token)
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", me.Code, me.Body.String())
	}

	duplicate := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "password123",
	}, "")
	assertErrorCode(t, duplicate, http.StatusConflict, "email_taken")

	login := performJSONRequest(router, http.MethodPost, "/api/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "password123",
	}, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.Code, login.Body.String())
	}

	badLogin := performJSONRequest(router, http.MethodPost, "/api/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "wrong-password",
	}, "")
	assertErrorCode(t, badLogin, http.StatusUnauthorized, "invalid_credentials")
}

func TestAuthValidationErrors(t *testing.T) {
	router, _ := newAuthTestRouter()

	recorder := performJSONRequest(router, http.MethodPost, "/api/auth/signup", map[string]string{
		"name":     "A",
		"email":    "not-an-email",
		"password": "short",
	}, "")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Error struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "validation_error" {
		t.Errorf("error code = %q, want validation_error", body.Error.Code)
	}
	for _, field := range []string{"name", "email", "password"} {
		if body.Error.Fields[field] == "" {
			t.Errorf("missing validation message for %q", field)
		}
	}
}

func TestMeRequiresToken(t *testing.T) {
	router, _ := newAuthTestRouter()

	recorder := performJSONRequest(router, http.MethodGet, "/api/auth/me", nil, "")
	assertErrorCode(t, recorder, http.StatusUnauthorized, "unauthorized")
}

func assertErrorCode(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()

	if recorder.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", recorder.Code, status, recorder.Body.String())
	}

	var body httpx.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != code {
		t.Errorf("error code = %q, want %q", body.Error.Code, code)
	}
}
