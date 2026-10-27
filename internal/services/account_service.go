package services

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/utils"
)

// AccountService handles all account-related business logic
type AccountService struct {
	db *gorm.DB
}

// NewAccountService creates a new instance of AccountService
func NewAccountService(db *gorm.DB) *AccountService {
	return &AccountService{db: db}
}

// Create creates a new account for a user.
// The account type must be one of the five ledger categories, the name must not
// be blank, and the currency is normalised to an upper-case three-letter code
// (defaulting to USD).
func (s *AccountService) Create(account *models.Account) error {
	accountType := models.AccountType(strings.TrimSpace(string(account.Type)))
	if !models.IsValidAccountType(string(accountType)) {
		return ErrInvalidAccountType
	}

	name := strings.TrimSpace(account.Name)
	if name == "" {
		return ErrInvalidAccountName
	}

	currency, err := normalizeCurrency(account.Currency)
	if err != nil {
		return err
	}

	account.Name = name
	account.Type = accountType
	account.Currency = currency

	return s.db.Create(account).Error
}

// GetByUserID returns a user's accounts grouped by type. Inactive accounts are
// skipped unless includeInactive is true, which the account management UI needs
// so deactivated accounts can be reactivated.
func (s *AccountService) GetByUserID(userID string, includeInactive bool) ([]models.Account, error) {
	var accounts []models.Account

	query := s.db.Where("user_id = ?", userID)
	if !includeInactive {
		query = query.Where("is_active = ?", true)
	}

	err := query.Order("type, name").Find(&accounts).Error

	return accounts, err
}

// GetByID returns a single account by ID.
// Returns ErrAccountNotFound if the account does not exist.
func (s *AccountService) GetByID(id string) (*models.Account, error) {
	var account models.Account

	err := s.db.First(&account, "id = ?", id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, ErrAccountNotFound
	case err != nil:
		return nil, err
	}

	return &account, nil
}

// Update applies new values to an account owned by the user.
//
// Ledger integrity rules: an account's type and currency can only change while
// it has no posted entries. Changing either after postings would silently
// reinterpret the account's balance history.
func (s *AccountService) Update(userID string, account *models.Account) error {
	existing, err := s.getOwned(userID, account.ID)
	if err != nil {
		return err
	}

	accountType := models.AccountType(strings.TrimSpace(string(account.Type)))
	if !models.IsValidAccountType(string(accountType)) {
		return ErrInvalidAccountType
	}

	name := strings.TrimSpace(account.Name)
	if name == "" {
		return ErrInvalidAccountName
	}

	currency, err := normalizeCurrency(account.Currency)
	if err != nil {
		return err
	}

	hasEntries, err := s.hasEntries(account.ID)
	if err != nil {
		return err
	}
	if hasEntries && accountType != existing.Type {
		return ErrAccountTypeLocked
	}
	if hasEntries && currency != existing.Currency {
		return ErrAccountCurrencyLocked
	}

	updates := map[string]interface{}{
		"name":        name,
		"type":        accountType,
		"description": account.Description,
		"currency":    currency,
		"is_active":   account.IsActive,
	}

	result := s.db.Model(&models.Account{}).
		Where("id = ? AND user_id = ?", account.ID, userID).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAccountNotFound
	}

	account.Name = name
	account.Type = accountType
	account.Currency = currency

	return nil
}

// Delete soft-deletes an account owned by the user.
//
// Accounts with posted entries cannot be deleted: hiding an account that carries
// history would break the ledger's audit trail. Deactivate it instead.
func (s *AccountService) Delete(userID, accountID string) error {
	if _, err := s.getOwned(userID, accountID); err != nil {
		return err
	}

	hasEntries, err := s.hasEntries(accountID)
	if err != nil {
		return err
	}
	if hasEntries {
		return ErrAccountHasEntries
	}

	result := s.db.
		Where("id = ? AND user_id = ?", accountID, userID).
		Delete(&models.Account{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAccountNotFound
	}

	return nil
}

// GetBalance calculates the current balance of an account.
//
// Entries are summed in integer cents so repeated postings cannot drift, then
// expressed in the account's normal balance direction: assets and expenses
// increase with debits, while liabilities, equity and revenue increase with
// credits.
func (s *AccountService) GetBalance(accountID string) (float64, error) {
	var account models.Account

	if err := s.db.First(&account, "id = ?", accountID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrAccountNotFound
		}
		return 0, err
	}

	debitCents, err := s.sumCents(accountID, models.Debit)
	if err != nil {
		return 0, err
	}

	creditCents, err := s.sumCents(accountID, models.Credit)
	if err != nil {
		return 0, err
	}

	balanceCents := debitCents - creditCents

	switch account.Type {
	case models.Liability, models.Equity, models.Revenue:
		balanceCents = -balanceCents
	}

	return utils.FromCents(balanceCents), nil
}

// sumCents totals the entries of one side of the ledger in integer cents.
func (s *AccountService) sumCents(accountID string, entryType models.EntryType) (int64, error) {
	var row struct {
		Total int64
	}

	err := s.db.Model(&models.Entry{}).
		Where("account_id = ? AND type = ?", accountID, entryType).
		Select("COALESCE(SUM(CAST(ROUND(amount * 100) AS INTEGER)), 0) AS total").
		Scan(&row).Error
	if err != nil {
		return 0, err
	}

	return row.Total, nil
}

// getOwned loads an account only if it belongs to the user.
func (s *AccountService) getOwned(userID, accountID string) (*models.Account, error) {
	var account models.Account

	err := s.db.
		Where("id = ? AND user_id = ?", accountID, userID).
		First(&account).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, ErrAccountNotFound
	case err != nil:
		return nil, err
	}

	return &account, nil
}

// hasEntries reports whether an account has any posted entries.
func (s *AccountService) hasEntries(accountID string) (bool, error) {
	var count int64

	if err := s.db.Model(&models.Entry{}).
		Where("account_id = ?", accountID).
		Count(&count).Error; err != nil {
		return false, err
	}

	return count > 0, nil
}

// normalizeCurrency upper-cases a currency code and defaults empty values to USD.
func normalizeCurrency(currency string) (string, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		return "USD", nil
	}
	if len(currency) != 3 {
		return "", ErrInvalidCurrency
	}

	for _, r := range currency {
		if r < 'A' || r > 'Z' {
			return "", ErrInvalidCurrency
		}
	}

	return currency, nil
}
