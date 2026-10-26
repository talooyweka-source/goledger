package services

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/models"
)

// AuthService handles all authentication-related business logic
type AuthService struct {
	db *gorm.DB
}

// NewAuthService creates a new instance of AuthService
// This is a constructor function - it initializes the service with a database connection
func NewAuthService(db *gorm.DB) *AuthService {
	return &AuthService{db: db}
}

// Register creates a new user account
// Steps:
// 1. Hash the user's password using bcrypt
// 2. Save the user to the database
func (s *AuthService) Register(user *models.User) error {
	// Emails are stored lower-case so the address is unique regardless of casing.
	user.Email = normalizeEmail(user.Email)

	// Fail early with a clear conflict instead of a database constraint error.
	var existing int64
	if err := s.db.Model(&models.User{}).
		Where("email = ?", user.Email).
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return ErrEmailTaken
	}

	// Hash the password with bcrypt
	// bcrypt.DefaultCost = 10 (good balance between security and performance)
	hashedPassword, err := bcrypt.GenerateFromPassword(
		[]byte(user.Password), // Convert password string to byte slice
		bcrypt.DefaultCost,    // Cost factor for hashing
	)
	if err != nil {
		return err
	}

	// Replace plaintext password with hashed version
	user.Password = string(hashedPassword)

	// Create the user in database. A concurrent registration can still hit the
	// unique index, so map that to the same conflict error.
	if err := s.db.Create(user).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrEmailTaken
		}
		return err
	}

	return nil
}

// normalizeEmail lower-cases and trims an address for storage and lookup.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Login authenticates a user and returns a JWT token
// Steps:
// 1. Find user by email
// 2. Verify password
// 3. Generate JWT token
func (s *AuthService) Login(email, password string) (string, error) {
	var user models.User

	// Find user by email
	// .Where("email = ?", email) - ? is a placeholder for the email value
	// .First(&user) - gets the first matching record
	if err := s.db.Where("email = ?", normalizeEmail(email)).First(&user).Error; err != nil {
		// Check if error is "record not found"
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", errors.New("invalid email or password")
		}
		return "", err
	}

	// Compare the provided password with the stored hash
	// bcrypt.CompareHashAndPassword returns nil if they match
	if err := bcrypt.CompareHashAndPassword(
		[]byte(user.Password), // Stored hash
		[]byte(password),      // Provided password
	); err != nil {
		return "", errors.New("invalid email or password")
	}

	// Generate JWT token
	token, err := s.generateJWT(user)
	if err != nil {
		return "", err
	}

	return token, nil
}

// generateJWT creates a new JWT token for a user
// JWT (JSON Web Token) contains claims about the user
func (s *AuthService) generateJWT(user models.User) (string, error) {
	// Get the JWT secret from environment variables
	// In production, this should be a long, random string
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return "", errors.New("JWT_SECRET not set in environment")
	}

	// Get expiry hours from environment (default to 24)
	expiryHours := 24
	if raw := os.Getenv("JWT_EXPIRY_HOURS"); raw != "" {
		hours, err := strconv.Atoi(raw)
		if err != nil || hours <= 0 {
			return "", errors.New("JWT_EXPIRY_HOURS must be a positive integer")
		}
		expiryHours = hours
	}

	// Create the JWT claims
	// Claims are the data stored in the token
	claims := jwt.MapClaims{
		"user_id": user.ID,                                                       // User identifier
		"email":   user.Email,                                                    // User email
		"name":    user.Name,                                                     // User name
		"exp":     time.Now().Add(time.Duration(expiryHours) * time.Hour).Unix(), // Expiration time
		"iat":     time.Now().Unix(),                                             // Issued at time
		"iss":     "goledger",                                                    // Issuer
	}

	// Create the token with claims
	// jwt.SigningMethodHS256 - HMAC-SHA256 algorithm
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// Sign the token with the secret key
	// This proves the token hasn't been tampered with
	return token.SignedString([]byte(secret))
}

// ValidateToken validates a JWT token and returns the user ID
// This is used by the auth middleware to authenticate requests
func (s *AuthService) ValidateToken(tokenString string) (string, error) {
	// Get the JWT secret
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return "", errors.New("JWT_SECRET not set")
	}

	// Parse and validate the token
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Verify the signing method is HMAC (what we used)
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})

	if err != nil {
		return "", err
	}

	// Extract claims if token is valid
	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		// Get user_id from claims
		userID, ok := claims["user_id"].(string)
		if !ok {
			return "", errors.New("user_id not found in token")
		}
		return userID, nil
	}

	return "", errors.New("invalid token")
}
