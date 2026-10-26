package services_test

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/models"
)

// createUser inserts a minimal user for a test.
func createUser(t *testing.T, db *gorm.DB, email string) models.User {
	t.Helper()

	user := models.User{Name: "Test User", Email: email, Password: "hashed"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

// createAccount inserts an account directly, bypassing service validation.
func createAccount(t *testing.T, db *gorm.DB, userID, name string, accountType models.AccountType) models.Account {
	t.Helper()

	account := models.Account{
		UserID:   userID,
		Name:     name,
		Type:     accountType,
		Currency: "USD",
		IsActive: true,
	}
	if err := db.Create(&account).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}
	return account
}

// postEntries stores a transaction with the given entries.
func postEntries(t *testing.T, db *gorm.DB, userID string, entries []models.Entry) models.Transaction {
	t.Helper()

	transaction := models.Transaction{
		UserID:      userID,
		Description: "test transaction",
		Date:        time.Now(),
	}
	if err := db.Create(&transaction).Error; err != nil {
		t.Fatalf("create transaction: %v", err)
	}

	for i := range entries {
		entries[i].TransactionID = transaction.ID
	}
	if err := db.Create(&entries).Error; err != nil {
		t.Fatalf("create entries: %v", err)
	}

	return transaction
}
