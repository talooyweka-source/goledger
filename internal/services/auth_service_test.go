package services_test

import (
	"errors"
	"testing"

	"github.com/golang-jwt/jwt/v5"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

func TestAuthServiceRegisterAndLogin(t *testing.T) {
	db := testutil.NewDB(t)
	t.Setenv("JWT_SECRET", "test-secret")

	service := services.NewAuthService(db)
	user := &models.User{
		Name:     "Alice",
		Email:    "  Alice@Example.com ",
		Password: "secret123",
	}

	if err := service.Register(user); err != nil {
		t.Fatalf("register: %v", err)
	}
	if user.Email != "alice@example.com" {
		t.Fatalf("expected the email to be normalised, got %q", user.Email)
	}
	if user.Password == "secret123" {
		t.Fatal("expected the password to be hashed")
	}

	// Registration is case-insensitive on email.
	duplicate := &models.User{Name: "Alice II", Email: "ALICE@example.com", Password: "secret123"}
	if err := service.Register(duplicate); !errors.Is(err, services.ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}

	token, err := service.Login("ALICE@EXAMPLE.COM", "secret123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if token == "" {
		t.Fatal("expected a token")
	}

	userID, err := service.ValidateToken(token)
	if err != nil {
		t.Fatalf("validate token: %v", err)
	}
	if userID != user.ID {
		t.Fatalf("expected user id %q, got %q", user.ID, userID)
	}

	if _, err := service.Login(user.Email, "wrong-password"); err == nil {
		t.Fatal("expected login to fail with a wrong password")
	}
}

func TestAuthServiceTokenExpiryHours(t *testing.T) {
	db := testutil.NewDB(t)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("JWT_EXPIRY_HOURS", "2")

	service := services.NewAuthService(db)
	user := &models.User{Name: "Alice", Email: "alice@example.com", Password: "secret123"}
	if err := service.Register(user); err != nil {
		t.Fatalf("register: %v", err)
	}

	tokenString, err := service.Login(user.Email, "secret123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return []byte("test-secret"), nil
	})
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatal("expected map claims")
	}

	issuedAt, ok := claims["iat"].(float64)
	if !ok {
		t.Fatal("expected an iat claim")
	}
	expiresAt, ok := claims["exp"].(float64)
	if !ok {
		t.Fatal("expected an exp claim")
	}

	const twoHours = 2 * 60 * 60
	if expiresAt-issuedAt != twoHours {
		t.Fatalf("expected a %v second lifetime, got %v", twoHours, expiresAt-issuedAt)
	}
}

func TestAuthServiceRejectsInvalidExpiry(t *testing.T) {
	db := testutil.NewDB(t)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("JWT_EXPIRY_HOURS", "not-a-number")

	service := services.NewAuthService(db)
	user := &models.User{Name: "Alice", Email: "alice@example.com", Password: "secret123"}
	if err := service.Register(user); err != nil {
		t.Fatalf("register: %v", err)
	}

	if _, err := service.Login(user.Email, "secret123"); err == nil {
		t.Fatal("expected login to fail with an invalid JWT_EXPIRY_HOURS")
	}
}
