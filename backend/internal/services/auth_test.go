package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"

	"live-poll/backend/internal/models"
)

type fakeUserStore struct {
	byEmail map[string]*models.User
	byID    map[string]*models.User
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{
		byEmail: make(map[string]*models.User),
		byID:    make(map[string]*models.User),
	}
}

func (f *fakeUserStore) Create(_ context.Context, user *models.User) error {
	if _, exists := f.byEmail[user.Email]; exists {
		return models.ErrEmailTaken
	}
	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
	}
	f.byEmail[user.Email] = user
	f.byID[user.ID.Hex()] = user
	return nil
}

func (f *fakeUserStore) FindByEmail(_ context.Context, email string) (*models.User, error) {
	user, exists := f.byEmail[email]
	if !exists {
		return nil, models.ErrUserNotFound
	}
	return user, nil
}

func (f *fakeUserStore) FindByID(_ context.Context, id string) (*models.User, error) {
	user, exists := f.byID[id]
	if !exists {
		return nil, models.ErrUserNotFound
	}
	return user, nil
}

func newTestAuthService() (*AuthService, *fakeUserStore) {
	store := newFakeUserStore()
	return NewAuthService(store, NewTokenService("test-secret-at-least-32-characters")), store
}

func TestSignupNormalizesInputAndHashesPassword(t *testing.T) {
	auth, _ := newTestAuthService()

	result, err := auth.Signup(context.Background(), SignupInput{
		Name:     "  Alice  ",
		Email:    "  ALICE@Example.com ",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Signup() error = %v", err)
	}

	if result.User.Name != "Alice" {
		t.Errorf("Name = %q, want %q", result.User.Name, "Alice")
	}
	if result.User.Email != "alice@example.com" {
		t.Errorf("Email = %q, want %q", result.User.Email, "alice@example.com")
	}
	if result.User.PasswordHash == "password123" {
		t.Fatal("password was stored in plain text")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(result.User.PasswordHash), []byte("password123")); err != nil {
		t.Errorf("stored hash does not match password: %v", err)
	}

	userID, err := auth.tokens.Parse(result.Token)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if userID != result.User.ID.Hex() {
		t.Errorf("token subject = %q, want %q", userID, result.User.ID.Hex())
	}
}

func TestSignupRejectsDuplicateEmail(t *testing.T) {
	auth, _ := newTestAuthService()
	input := SignupInput{Name: "Alice", Email: "alice@example.com", Password: "password123"}

	if _, err := auth.Signup(context.Background(), input); err != nil {
		t.Fatalf("first Signup() error = %v", err)
	}
	_, err := auth.Signup(context.Background(), input)
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("second Signup() error = %v, want ErrEmailTaken", err)
	}
}

func TestSignupValidation(t *testing.T) {
	tests := []struct {
		name  string
		input SignupInput
		field string
	}{
		{
			name:  "name too short",
			input: SignupInput{Name: "A", Email: "alice@example.com", Password: "password123"},
			field: "name",
		},
		{
			name:  "name too long",
			input: SignupInput{Name: strings.Repeat("a", 51), Email: "alice@example.com", Password: "password123"},
			field: "name",
		},
		{
			name:  "invalid email",
			input: SignupInput{Name: "Alice", Email: "not-an-email", Password: "password123"},
			field: "email",
		},
		{
			name:  "email without dotted domain",
			input: SignupInput{Name: "Alice", Email: "alice@example", Password: "password123"},
			field: "email",
		},
		{
			name:  "password too short",
			input: SignupInput{Name: "Alice", Email: "alice@example.com", Password: "short"},
			field: "password",
		},
		{
			name:  "password over bcrypt limit",
			input: SignupInput{Name: "Alice", Email: "alice@example.com", Password: strings.Repeat("a", 73)},
			field: "password",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			auth, _ := newTestAuthService()
			_, err := auth.Signup(context.Background(), test.input)

			var validationError *ValidationError
			if !errors.As(err, &validationError) {
				t.Fatalf("Signup() error = %v, want *ValidationError", err)
			}
			if validationError.Fields[test.field] == "" {
				t.Errorf("missing validation message for %q: %v", test.field, validationError.Fields)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	auth, _ := newTestAuthService()
	if _, err := auth.Signup(context.Background(), SignupInput{
		Name:     "Alice",
		Email:    "alice@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Signup() error = %v", err)
	}

	result, err := auth.Login(context.Background(), "ALICE@example.com", "password123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if result.User.Email != "alice@example.com" {
		t.Errorf("Email = %q, want normalized email", result.User.Email)
	}
	if result.Token == "" {
		t.Error("Login() returned an empty token")
	}

	if _, err := auth.Login(context.Background(), "alice@example.com", "wrong-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("Login() error = %v, want ErrInvalidCredentials", err)
	}
	if _, err := auth.Login(context.Background(), "nobody@example.com", "password123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("Login() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestGetUser(t *testing.T) {
	auth, _ := newTestAuthService()
	result, err := auth.Signup(context.Background(), SignupInput{
		Name:     "Alice",
		Email:    "alice@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Signup() error = %v", err)
	}

	user, err := auth.GetUser(context.Background(), result.User.ID.Hex())
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if user.Email != "alice@example.com" {
		t.Errorf("Email = %q, want %q", user.Email, "alice@example.com")
	}

	if _, err := auth.GetUser(context.Background(), bson.NewObjectID().Hex()); !errors.Is(err, models.ErrUserNotFound) {
		t.Errorf("GetUser() error = %v, want ErrUserNotFound", err)
	}
}
