package services

import (
	"errors"
	"testing"
)

func TestTokenServiceIssueAndParse(t *testing.T) {
	tokens := NewTokenService("test-secret-at-least-32-characters")

	token, err := tokens.Issue("user-123")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	userID, err := tokens.Parse(token)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if userID != "user-123" {
		t.Errorf("Parse() = %q, want %q", userID, "user-123")
	}
}

func TestTokenServiceRejectsUntrustedTokens(t *testing.T) {
	tokens := NewTokenService("test-secret-at-least-32-characters")
	otherTokens := NewTokenService("a-different-secret-at-least-32-chars")

	token, err := otherTokens.Issue("user-123")
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := tokens.Parse(token); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("Parse() error = %v, want ErrInvalidToken", err)
	}
	if _, err := tokens.Parse("not-a-token"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("Parse() error = %v, want ErrInvalidToken", err)
	}
}
