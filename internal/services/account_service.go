package services

import (
	"errors"

	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/models"
)

// AccountService handles all account-related business logic
type AccountService struct {
	db *gorm.DB
}

// NewAccountService creates a new instance of AccountService
func NewAccountService(db *gorm.DB) *AccountService {
	return &AccountService{db: db}
}

// Create creates a new account for a user
// Validates the account type and sets default values
func (s *AccountService) Create(account *models.Account) error {
	// Validate account type
	// This ensures only valid account types are created
	if !models.IsValidAccountType(string(account.Type)) {
		return errors.New("invalid account type")
	}

	// Set default currency if not provided
	if account.Currency == "" {
		account.Currency = "USD"
	}

	// Create the account in database
	return s.db.Create(account).Error
}

// GetByUserID returns all accounts for a specific user
// Only returns active accounts (is_active = true)
func (s *AccountService) GetByUserID(userID string) ([]models.Account, error) {
	var accounts []models.Account
	
	// Query: SELECT * FROM accounts WHERE user_id = ? AND is_active = true ORDER BY type, name
	err := s.db.
		Where("user_id = ? AND is_active = ?", userID, true).
		Order("type, name"). // Order by account type, then by name
		Find(&accounts).Error
	
	return accounts, err
}

// GetByID returns a single account by ID
// Returns error if account not found
func (s *AccountService) GetByID(id string) (*models.Account, error) {
	var account models.Account
	
	// Query: SELECT * FROM accounts WHERE id = ?
	err := s.db.First(&account, "id = ?", id).Error
	if err != nil {
		// Check if error is "record not found"
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("account not found")
		}
		return nil, err
	}
	return &account, nil
}

// Update updates an account
// Saves all fields of the account
func (s *AccountService) Update(account *models.Account) error {
	return s.db.Save(account).Error
}

// Delete soft-deletes an account
// Soft delete means it sets deleted_at timestamp instead of actually deleting
// The account can be recovered if needed
func (s *AccountService) Delete(id string) error {
	return s.db.Delete(&models.Account{}, "id = ?", id).Error
}

// GetBalance calculates the current balance of an account
// This is a key function for accounting systems
func (s *AccountService) GetBalance(accountID string) (float64, error) {
	var account models.Account
	
	// First, get the account to know its type
	if err := s.db.First(&account, "id = ?", accountID).Error; err != nil {
		return 0, err
	}

	// Calculate sum of debit entries
	// COALESCE returns 0 if SUM is NULL (no entries)
	var totalDebits float64
	s.db.Model(&models.Entry{}).
		Where("account_id = ? AND type = ?", accountID, models.Debit).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&totalDebits)

	// Calculate sum of credit entries
	var totalCredits float64
	s.db.Model(&models.Entry{}).
		Where("account_id = ? AND type = ?", accountID, models.Credit).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&totalCredits)

	// For accounting:
	// - Asset accounts: Debits increase, Credits decrease
	// - Liability accounts: Credits increase, Debits decrease
	// - Equity accounts: Credits increase, Debits decrease
	// - Revenue accounts: Credits increase, Debits decrease
	// - Expense accounts: Debits increase, Credits decrease
	
	// Start with debit - credit
	balance := totalDebits - totalCredits

	// Adjust based on account type
	// For liability, equity, and revenue accounts, balance is opposite
	switch account.Type {
	case models.Liability, models.Equity, models.Revenue:
		balance = -balance
	}

	return balance, nil
}
