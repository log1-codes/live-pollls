package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

const authRequestTimeout = 10 * time.Second

// AuthHandler exposes signup, login, and current-user endpoints.
type AuthHandler struct {
	auth *services.AuthService
}

// NewAuthHandler creates an AuthHandler.
func NewAuthHandler(auth *services.AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

type signupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
}

type authResponse struct {
	Token string       `json:"token"`
	User  userResponse `json:"user"`
}

// Signup creates an account and returns a token and the public user.
func (h *AuthHandler) Signup(c *gin.Context) {
	var request signupRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.RespondError(c, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), authRequestTimeout)
	defer cancel()

	result, err := h.auth.Signup(ctx, services.SignupInput{
		Name:     request.Name,
		Email:    request.Email,
		Password: request.Password,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, authResponse{
		Token: result.Token,
		User:  toUserResponse(result.User),
	})
}

// Login verifies credentials and returns a token and the public user.
func (h *AuthHandler) Login(c *gin.Context) {
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.RespondError(c, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), authRequestTimeout)
	defer cancel()

	result, err := h.auth.Login(ctx, request.Email, request.Password)
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, authResponse{
		Token: result.Token,
		User:  toUserResponse(result.User),
	})
}

// Me returns the authenticated user. It must run behind AuthRequired.
func (h *AuthHandler) Me(c *gin.Context) {
	value, exists := c.Get(httpx.UserIDContextKey)
	userID, ok := value.(string)
	if !exists || !ok || userID == "" {
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), authRequestTimeout)
	defer cancel()

	user, err := h.auth.GetUser(ctx, userID)
	if err != nil {
		if errors.Is(err, models.ErrUserNotFound) {
			httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		log.Printf("auth: get current user: %v", err)
		httpx.RespondError(c, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(user)})
}

// handleError maps service errors to consistent HTTP responses.
func (h *AuthHandler) handleError(c *gin.Context, err error) {
	var validationError *services.ValidationError
	switch {
	case errors.As(err, &validationError):
		httpx.RespondValidationError(c, validationError.Fields)
	case errors.Is(err, services.ErrEmailTaken):
		httpx.RespondError(c, http.StatusConflict, "email_taken", "an account with this email already exists")
	case errors.Is(err, services.ErrInvalidCredentials):
		httpx.RespondError(c, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
	default:
		log.Printf("auth: %v", err)
		httpx.RespondError(c, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
	}
}

func toUserResponse(user *models.User) userResponse {
	return userResponse{
		ID:        user.ID.Hex(),
		Name:      user.Name,
		Email:     user.Email,
		CreatedAt: user.CreatedAt,
	}
}
