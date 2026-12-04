package services

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"live-poll/backend/internal/models"
)

const (
	minNameLength     = 2
	maxNameLength     = 50
	minPasswordLength = 8
	maxPasswordBytes  = 72 // bcrypt ignores bytes beyond 72
	maxEmailLength    = 254
)

var (
	// ErrInvalidCredentials deliberately does not distinguish between an
	// unknown email and a wrong password.
	ErrInvalidCredentials = errors.New("invalid email or password")

	// ErrEmailTaken indicates that the email is already registered.
	ErrEmailTaken = errors.New("email already registered")
)

// ValidationError carries per-field validation messages for API responses.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

// UserStore is the persistence behavior required by AuthService.
type UserStore interface {
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindByID(ctx context.Context, id string) (*models.User, error)
}

// AuthService implements signup, login, and current-user lookup.
type AuthService struct {
	users  UserStore
	tokens *TokenService
}

// NewAuthService creates an AuthService.
func NewAuthService(users UserStore, tokens *TokenService) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

// SignupInput is the data required to create an account.
type SignupInput struct {
	Name     string
	Email    string
	Password string
}

// AuthResult is returned after a successful signup or login.
type AuthResult struct {
	User  *models.User
	Token string
}

// Signup validates the input, hashes the password, and creates a user.
func (s *AuthService) Signup(ctx context.Context, input SignupInput) (*AuthResult, error) {
	name := strings.TrimSpace(input.Name)
	email := normalizeEmail(input.Email)

	if fields := validateSignup(name, email, input.Password); len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.users.Create(ctx, user); err != nil {
		if errors.Is(err, models.ErrEmailTaken) {
			return nil, ErrEmailTaken
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	token, err := s.tokens.Issue(user.ID.Hex())
	if err != nil {
		return nil, err
	}

	return &AuthResult{User: user, Token: token}, nil
}

// Login verifies credentials and issues a token.
func (s *AuthService) Login(ctx context.Context, email, password string) (*AuthResult, error) {
	email = normalizeEmail(email)

	if fields := validateLogin(email, password); len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, models.ErrUserNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("find user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	token, err := s.tokens.Issue(user.ID.Hex())
	if err != nil {
		return nil, err
	}

	return &AuthResult{User: user, Token: token}, nil
}

// GetUser returns the user identified by a token subject.
func (s *AuthService) GetUser(ctx context.Context, userID string) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// normalizeEmail trims whitespace and lowercases an email for storage and
// lookup. The unique index therefore compares normalized addresses.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateSignup(name, email, password string) map[string]string {
	fields := make(map[string]string)

	if message := validateName(name); message != "" {
		fields["name"] = message
	}
	if message := validateEmail(email); message != "" {
		fields["email"] = message
	}
	if message := validatePassword(password); message != "" {
		fields["password"] = message
	}

	return fields
}

func validateLogin(email, password string) map[string]string {
	fields := make(map[string]string)

	if message := validateEmail(email); message != "" {
		fields["email"] = message
	}
	if message := validatePassword(password); message != "" {
		fields["password"] = message
	}

	return fields
}

func validateName(name string) string {
	length := utf8.RuneCountInString(name)
	if length < minNameLength || length > maxNameLength {
		return "name must be between 2 and 50 characters"
	}
	return ""
}

func validateEmail(email string) string {
	if email == "" {
		return "email is required"
	}
	if len(email) > maxEmailLength {
		return "email is too long"
	}

	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "email must be a valid email address"
	}

	at := strings.LastIndex(email, "@")
	if at < 1 || at == len(email)-1 || !strings.Contains(email[at+1:], ".") {
		return "email must be a valid email address"
	}

	return ""
}

func validatePassword(password string) string {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return "password must be at least 8 characters"
	}
	if len([]byte(password)) > maxPasswordBytes {
		return "password must be at most 72 bytes"
	}
	return ""
}
