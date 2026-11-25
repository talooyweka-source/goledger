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

	// Create the parent records first.
	user := &models.User{
		Name:     "Alice",
		Email:    "alice@example.com",
		Password: "hashed",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	business := &models.Business{
		Name:         "Talo Enterprises",
		Country:      "Kenya",
		BaseCurrency: "KES",
	}
	if err := db.Create(business).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}

	// Create the membership using real parent IDs.
	membership := &models.BusinessMembership{
		BusinessID: business.ID,
		UserID:     user.ID,
		Role:       models.BusinessOwner,
	}
	if err := db.Create(membership).Error; err != nil {
		t.Fatalf("create membership: %v", err)
	}

	// Create the remaining records.
	account := &models.Account{
		UserID:   user.ID,
		Name:     "Cash",
		Type:     models.Asset,
		Currency: "USD",
		IsActive: true,
	}
	if err := db.Create(account).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}

	transaction := &models.Transaction{
		Description: "Sale",
	}
	if err := db.Create(transaction).Error; err != nil {
		t.Fatalf("create transaction: %v", err)
	}

	entry := &models.Entry{
		AccountID: account.ID,
		Type:      models.Debit,
		Amount:    10,
	}
	if err := db.Create(entry).Error; err != nil {
		t.Fatalf("create entry: %v", err)
	}

	// Every record should receive a valid UUID.
	records := map[string]string{
		"user":        user.ID,
		"business":    business.ID,
		"membership":  membership.ID,
		"account":     account.ID,
		"transaction": transaction.ID,
		"entry":       entry.ID,
	}

	for name, id := range records {
		if !uuidV4.MatchString(id) {
			t.Errorf("expected %s ID to be a v4 UUID, got %q", name, id)
		}
	}

	// Two records must never share an ID.
	ids := make(map[string]bool)

	for name, id := range records {
		if ids[id] {
			t.Errorf("%s has a duplicate ID: %s", name, id)
		}
		ids[id] = true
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
func TestIsValidBusinessRole(t *testing.T) {
	valid := []string{
		"Owner",
		"Administrator",
		"Accountant",
		"Auditor",
		"Viewer",
	}

	for _, role := range valid {
		if !models.IsValidBusinessRole(role) {
			t.Errorf("expected %q to be valid", role)
		}
	}

	invalid := []string{
		"",
		"owner",
		"Manager",
		"SuperAdmin",
		"Guest",
	}

	for _, role := range invalid {
		if models.IsValidBusinessRole(role) {
			t.Errorf("expected %q to be invalid", role)
		}
	}
}
func TestBusinessMembershipUniqueUserPerBusiness(t *testing.T) {
	db := testutil.NewDB(t)

	business := &models.Business{
		Name:         "Talo Enterprises",
		Country:      "Kenya",
		BaseCurrency: "KES",
	}
	if err := db.Create(business).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}

	user := &models.User{
		Name:     "Ian",
		Email:    "ian@example.com",
		Password: "hashed",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	firstMembership := &models.BusinessMembership{
		BusinessID: business.ID,
		UserID:     user.ID,
		Role:       models.BusinessOwner,
	}
	if err := db.Create(firstMembership).Error; err != nil {
		t.Fatalf("create first membership: %v", err)
	}

	duplicateMembership := &models.BusinessMembership{
		BusinessID: business.ID,
		UserID:     user.ID,
		Role:       models.BusinessAccountant,
	}

	if err := db.Create(duplicateMembership).Error; err == nil {
		t.Fatal("expected duplicate membership to be rejected")
	}
}
func TestUserCanJoinMultipleBusinesses(t *testing.T) {
	db := testutil.NewDB(t)

	user := &models.User{
		Name:     "Ian",
		Email:    "ian@example.com",
		Password: "hashed",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	businesses := []models.Business{
		{Name: "Talo Enterprises", Country: "Kenya", BaseCurrency: "KES"},
		{Name: "Kisumu Supplies", Country: "Kenya", BaseCurrency: "KES"},
		{Name: "Lakeview Services", Country: "Kenya", BaseCurrency: "KES"},
	}

	for i := range businesses {
		if err := db.Create(&businesses[i]).Error; err != nil {
			t.Fatalf("create business %d: %v", i+1, err)
		}
	}

	roles := []models.BusinessRole{
		models.BusinessOwner,
		models.BusinessAccountant,
		models.BusinessViewer,
	}

	for i := range businesses {
		membership := &models.BusinessMembership{
			BusinessID: businesses[i].ID,
			UserID:     user.ID,
			Role:       roles[i],
		}

		if err := db.Create(membership).Error; err != nil {
			t.Fatalf("create membership for %s: %v", businesses[i].Name, err)
		}
	}

	var count int64
	if err := db.Model(&models.BusinessMembership{}).
		Where("user_id = ?", user.ID).
		Count(&count).Error; err != nil {
		t.Fatalf("count memberships: %v", err)
	}

	if count != 3 {
		t.Fatalf("expected 3 memberships, got %d", count)
	}
}
func TestBusinessFinancialYearStartMonth(t *testing.T) {
	db := testutil.NewDB(t)

	t.Run("defaults to January", func(t *testing.T) {
		business := &models.Business{
			Name:         "Talo Enterprises",
			Country:      "Kenya",
			BaseCurrency: "KES",
		}

		if err := db.Create(business).Error; err != nil {
			t.Fatalf("create business: %v", err)
		}

		if business.FinancialYearStartMonth != 1 {
			t.Fatalf(
				"expected default financial year month 1, got %d",
				business.FinancialYearStartMonth,
			)
		}
	})

	t.Run("allows a custom financial year month", func(t *testing.T) {
		business := &models.Business{
			Name:                    "Kisumu Supplies",
			Country:                 "Kenya",
			BaseCurrency:            "KES",
			FinancialYearStartMonth: 4,
		}

		if err := db.Create(business).Error; err != nil {
			t.Fatalf("create business: %v", err)
		}

		if business.FinancialYearStartMonth != 4 {
			t.Fatalf(
				"expected financial year month 4, got %d",
				business.FinancialYearStartMonth,
			)
		}
	})
}
func TestBusinessRejectsInvalidFinancialYearStartMonth(t *testing.T) {
	db := testutil.NewDB(t)

	tests := []struct {
		name  string
		month int
	}{
		{
			name:  "negative month is invalid",
			month: -1,
		},
		{
			name:  "month thirteen is invalid",
			month: 13,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			business := &models.Business{
				Name:                    "Test Business",
				Country:                 "Kenya",
				BaseCurrency:            "KES",
				FinancialYearStartMonth: tt.month,
			}

			err := db.Create(business).Error

			if err == nil {
				t.Fatalf(
					"expected an error for financial year start month %d, but got none",
					tt.month,
				)
			}
		})
	}
}
func TestBusinessMembershipRejectsInvalidRole(t *testing.T) {
	db := testutil.NewDB(t)

	business := &models.Business{
		Name:         "Talo Enterprises",
		Country:      "Kenya",
		BaseCurrency: "KES",
	}

	if err := db.Create(business).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}

	user := &models.User{
		Name:     "Ian",
		Email:    "ian@example.com",
		Password: "hashed",
	}

	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	membership := &models.BusinessMembership{
		BusinessID: business.ID,
		UserID:     user.ID,
		Role:       "SuperAdmin",
	}

	err := db.Create(membership).Error

	if err == nil {
		t.Fatal("expected invalid membership role to be rejected")
	}
}
func TestBusinessRejectsInvalidRequiredFields(t *testing.T) {
	tests := []struct {
		name     string
		business models.Business
	}{
		{
			name: "missing name",
			business: models.Business{
				Country:      "Kenya",
				BaseCurrency: "KES",
			},
		},
		{
			name: "missing country",
			business: models.Business{
				Name:         "Talo Enterprises",
				BaseCurrency: "KES",
			},
		},
		{
			name: "missing currency",
			business: models.Business{
				Name:    "Talo Enterprises",
				Country: "Kenya",
			},
		},
		{
			name: "invalid currency length",
			business: models.Business{
				Name:         "Talo Enterprises",
				Country:      "Kenya",
				BaseCurrency: "KE",
			},
		},
		{
			name: "currency contains numbers",
			business: models.Business{
				Name:         "Talo Enterprises",
				Country:      "Kenya",
				BaseCurrency: "K3S",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testutil.NewDB(t)

			err := db.Create(&tt.business).Error

			if err == nil {
				t.Fatal("expected invalid business information to be rejected")
			}
		})
	}
}
func TestBusinessNormalizesInput(t *testing.T) {
	db := testutil.NewDB(t)

	business := models.Business{
		Name:         "  Talo Enterprises  ",
		Country:      "  Kenya  ",
		BaseCurrency: " kes ",
	}

	if err := db.Create(&business).Error; err != nil {
		t.Fatalf("expected business to be created, got error: %v", err)
	}

	if business.Name != "Talo Enterprises" {
		t.Errorf("expected trimmed name, got %q", business.Name)
	}

	if business.Country != "Kenya" {
		t.Errorf("expected trimmed country, got %q", business.Country)
	}

	if business.BaseCurrency != "KES" {
		t.Errorf("expected uppercase currency, got %q", business.BaseCurrency)
	}
}
func TestBusinessMembershipRejectsMissingReferences(t *testing.T) {
	db := testutil.NewDB(t)

	// Create a real business.
	business := &models.Business{
		Name:         "Talo Enterprises",
		Country:      "Kenya",
		BaseCurrency: "KES",
	}
	if err := db.Create(business).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}

	// Create a real user.
	user := &models.User{
		Name:     "Ian",
		Email:    "ian@example.com",
		Password: "hashed",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	t.Run("rejects nonexistent user", func(t *testing.T) {
		membership := &models.BusinessMembership{
			BusinessID: business.ID,
			UserID:     "nonexistent-user",
			Role:       models.BusinessOwner,
		}

		if err := db.Create(membership).Error; err == nil {
			t.Fatal("expected membership with nonexistent user to be rejected")
		}
	})

	t.Run("rejects nonexistent business", func(t *testing.T) {
		membership := &models.BusinessMembership{
			BusinessID: "nonexistent-business",
			UserID:     user.ID,
			Role:       models.BusinessOwner,
		}

		if err := db.Create(membership).Error; err == nil {
			t.Fatal("expected membership with nonexistent business to be rejected")
		}
	})
}
func TestBusinessMembershipPreventsParentDeletion(t *testing.T) {
	db := testutil.NewDB(t)

	user := &models.User{
		Name:     "Ian",
		Email:    "ian@example.com",
		Password: "hashed",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	business := &models.Business{
		Name:         "Talo Enterprises",
		Country:      "Kenya",
		BaseCurrency: "KES",
	}
	if err := db.Create(business).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}

	membership := &models.BusinessMembership{
		UserID:     user.ID,
		BusinessID: business.ID,
		Role:       models.BusinessOwner,
	}
	if err := db.Create(membership).Error; err != nil {
		t.Fatalf("create membership: %v", err)
	}

	t.Run("prevents deleting user with membership", func(t *testing.T) {
		err := db.Unscoped().Delete(&models.User{}, "id = ?", user.ID).Error
		if err == nil {
			t.Fatal("expected deletion of user with membership to be rejected")
		}
	})

	t.Run("prevents deleting business with membership", func(t *testing.T) {
		err := db.Unscoped().Delete(&models.Business{}, "id = ?", business.ID).Error
		if err == nil {
			t.Fatal("expected deletion of business with membership to be rejected")
		}
	})
}
