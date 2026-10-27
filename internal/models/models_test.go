package models_test

import (
	"regexp"
	"testing"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestCreateAssignsUUIDPrimaryKeys(t *testing.T) {
	db := testutil.NewDB(t)

	user := &models.User{Name: "Alice", Email: "alice@example.com", Password: "hashed"}
	account := &models.Account{UserID: "placeholder", Name: "Cash", Type: models.Asset, Currency: "USD", IsActive: true}
	transaction := &models.Transaction{Description: "Sale"}
	entry := &models.Entry{AccountID: "placeholder", Type: models.Debit, Amount: 10}

	for name, record := range map[string]interface{}{
		"user":        user,
		"account":     account,
		"transaction": transaction,
		"entry":       entry,
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	for name, id := range map[string]string{
		"user":        user.ID,
		"account":     account.ID,
		"transaction": transaction.ID,
		"entry":       entry.ID,
	} {
		if !uuidV4.MatchString(id) {
			t.Fatalf("expected %s ID to be a v4 UUID, got %q", name, id)
		}
	}

	// Two records must never share an ID.
	if user.ID == account.ID || account.ID == transaction.ID || transaction.ID == entry.ID {
		t.Fatal("expected every record to receive a distinct ID")
	}
}

func TestCreateKeepsProvidedID(t *testing.T) {
	db := testutil.NewDB(t)

	user := &models.User{ID: "fixed-id", Name: "Alice", Email: "alice@example.com", Password: "hashed"}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.ID != "fixed-id" {
		t.Fatalf("expected the provided ID to be kept, got %q", user.ID)
	}
}

func TestIsValidAccountType(t *testing.T) {
	valid := []string{"Asset", "Liability", "Equity", "Revenue", "Expense"}
	for _, accountType := range valid {
		if !models.IsValidAccountType(accountType) {
			t.Fatalf("expected %q to be valid", accountType)
		}
	}

	for _, accountType := range []string{"", "asset", "Income", "Nonsense"} {
		if models.IsValidAccountType(accountType) {
			t.Fatalf("expected %q to be invalid", accountType)
		}
	}
}

func TestIsValidEntryType(t *testing.T) {
	for _, entryType := range []string{"Debit", "Credit"} {
		if !models.IsValidEntryType(entryType) {
			t.Fatalf("expected %q to be valid", entryType)
		}
	}

	for _, entryType := range []string{"", "debit", "Transfer"} {
		if models.IsValidEntryType(entryType) {
			t.Fatalf("expected %q to be invalid", entryType)
		}
	}
}
