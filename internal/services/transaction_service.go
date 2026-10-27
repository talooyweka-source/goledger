package services

import (
	"errors"
	"math"
	"time"

	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/utils"
)

// maxEntriesPerTransaction caps the size of a single posting.
const maxEntriesPerTransaction = 500

// TransactionService handles all transaction and entry business logic.
type TransactionService struct {
	db *gorm.DB
}

// NewTransactionService creates a new instance of TransactionService.
func NewTransactionService(db *gorm.DB) *TransactionService {
	return &TransactionService{db: db}
}

// createOptions carries the differences between a normal posting and a reversal.
type createOptions struct {
	// allowInactiveAccounts lets a reversal post against accounts that were
	// deactivated after the original transaction was recorded.
	allowInactiveAccounts bool
}

// Create validates and stores a balanced transaction together with its entries.
// Validation rules:
//   - at least two entries
//   - every entry references an account owned by the user and is active
//   - every entry type is Debit or Credit and every amount is a positive,
//     whole number of cents
//   - all referenced accounts share one currency
//   - total debits equal total credits
func (s *TransactionService) Create(transaction *models.Transaction, entries []models.Entry) error {
	return s.db.Transaction(func(dbtx *gorm.DB) error {
		return s.create(dbtx, transaction, entries, createOptions{})
	})
}

// create performs the validation and writes using the supplied handle, so callers
// can compose it inside a wider database transaction.
func (s *TransactionService) create(dbtx *gorm.DB, transaction *models.Transaction, entries []models.Entry, opts createOptions) error {
	if len(entries) < 2 {
		return ErrTooFewEntries
	}
	if len(entries) > maxEntriesPerTransaction {
		return ErrTooManyEntries
	}

	accountIDs := make([]string, 0, len(entries))
	uniqueAccounts := make(map[string]struct{}, len(entries))
	var totalDebits, totalCredits int64

	for i := range entries {
		entry := &entries[i]

		if entry.AccountID == "" {
			return ErrMissingAccount
		}
		if !models.IsValidEntryType(string(entry.Type)) {
			return ErrInvalidEntryType
		}

		// Amounts are validated and stored as whole cents so that repeated
		// additions stay exact.
		cents, ok := utils.ToCents(entry.Amount)
		if !ok {
			switch {
			case math.IsNaN(entry.Amount), math.IsInf(entry.Amount, 0), entry.Amount <= 0:
				return ErrInvalidAmount
			case entry.Amount > utils.MaxAmount:
				return ErrAmountTooLarge
			default:
				return ErrSubCentAmount
			}
		}
		entry.Amount = utils.FromCents(cents)

		switch entry.Type {
		case models.Debit:
			totalDebits += cents
		case models.Credit:
			totalCredits += cents
		}

		accountIDs = append(accountIDs, entry.AccountID)
		uniqueAccounts[entry.AccountID] = struct{}{}
	}

	if totalDebits != totalCredits {
		return ErrUnbalanced
	}

	// Load the referenced accounts to check ownership, existence, state and currency.
	query := dbtx.
		Select("id", "currency", "is_active").
		Where("user_id = ? AND id IN ?", transaction.UserID, accountIDs)
	if !opts.allowInactiveAccounts {
		query = query.Where("is_active = ?", true)
	}

	var accounts []models.Account
	if err := query.Find(&accounts).Error; err != nil {
		return err
	}
	if len(accounts) != len(uniqueAccounts) {
		return ErrAccountNotFound
	}

	currency := accounts[0].Currency
	for _, account := range accounts[1:] {
		if account.Currency != currency {
			return ErrCurrencyMismatch
		}
	}

	if transaction.Date.IsZero() {
		transaction.Date = time.Now()
	}

	// The caller's transaction makes the transaction and its entries atomic.
	if err := dbtx.Create(transaction).Error; err != nil {
		return err
	}

	for i := range entries {
		entries[i].TransactionID = transaction.ID
	}

	return dbtx.Create(&entries).Error
}

// GetByID returns a transaction owned by the user together with its entries.
func (s *TransactionService) GetByID(userID, id string) (*models.Transaction, []models.Entry, error) {
	var transaction models.Transaction

	err := s.db.
		Where("id = ? AND user_id = ?", id, userID).
		First(&transaction).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrTransactionNotFound
		}
		return nil, nil, err
	}

	var entries []models.Entry
	if err := s.db.
		Where("transaction_id = ?", transaction.ID).
		Order("created_at, id").
		Find(&entries).Error; err != nil {
		return nil, nil, err
	}

	return &transaction, entries, nil
}

// TransactionFilter narrows and pages a transaction listing.
// EndDate is exclusive: a transaction dated exactly at EndDate is not included.
type TransactionFilter struct {
	UserID    string
	StartDate *time.Time
	EndDate   *time.Time
	Page      int
	PageSize  int
}

// List returns one page of a user's transactions, newest first, with their entries,
// together with the total number of transactions matching the filter.
func (s *TransactionService) List(filter TransactionFilter) ([]models.Transaction, map[string][]models.Entry, int64, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}

	// Build the filters twice: GORM statements are not safe to reuse after Count.
	matching := func() *gorm.DB {
		query := s.db.Model(&models.Transaction{}).Where("user_id = ?", filter.UserID)
		if filter.StartDate != nil {
			query = query.Where("date >= ?", *filter.StartDate)
		}
		if filter.EndDate != nil {
			query = query.Where("date < ?", *filter.EndDate)
		}
		return query
	}

	var total int64
	if err := matching().Count(&total).Error; err != nil {
		return nil, nil, 0, err
	}

	var transactions []models.Transaction
	if err := matching().
		Order("date DESC, created_at DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&transactions).Error; err != nil {
		return nil, nil, 0, err
	}

	grouped, err := s.entriesFor(transactions)
	if err != nil {
		return nil, nil, 0, err
	}

	return transactions, grouped, total, nil
}

// entriesFor loads the entries of several transactions in one query and groups
// them by transaction ID.
func (s *TransactionService) entriesFor(transactions []models.Transaction) (map[string][]models.Entry, error) {
	if len(transactions) == 0 {
		return map[string][]models.Entry{}, nil
	}

	ids := make([]string, len(transactions))
	for i, transaction := range transactions {
		ids[i] = transaction.ID
	}

	var entries []models.Entry
	if err := s.db.
		Where("transaction_id IN ?", ids).
		Order("created_at, id").
		Find(&entries).Error; err != nil {
		return nil, err
	}

	grouped := make(map[string][]models.Entry, len(transactions))
	for _, entry := range entries {
		grouped[entry.TransactionID] = append(grouped[entry.TransactionID], entry)
	}

	return grouped, nil
}

// Reverse voids a transaction by posting its mirror image: the same accounts and
// amounts with every debit and credit swapped. The original transaction is left
// untouched so the audit trail stays intact. A transaction can only be reversed once.
//
// Reversals may post against accounts that have since been deactivated, because
// the original posting already happened and must be undoable.
func (s *TransactionService) Reverse(userID, transactionID string) (*models.Transaction, []models.Entry, error) {
	original, entries, err := s.GetByID(userID, transactionID)
	if err != nil {
		return nil, nil, err
	}

	description := "Reversal of transaction " + original.ID
	if original.Description != "" {
		description = "Reversal of: " + original.Description
	}

	reversal := &models.Transaction{
		UserID:       userID,
		Description:  description,
		Date:         time.Now(),
		ReversalOfID: &original.ID,
	}

	mirrored := make([]models.Entry, len(entries))
	for i, entry := range entries {
		mirrored[i] = models.Entry{
			AccountID: entry.AccountID,
			Type:      oppositeEntryType(entry.Type),
			Amount:    entry.Amount,
		}
	}

	// The existence check and the insert share one database transaction, so two
	// concurrent reversal attempts cannot both succeed. The unique index on
	// reversal_of_id is the final backstop.
	err = s.db.Transaction(func(dbtx *gorm.DB) error {
		var reversed int64
		if err := dbtx.Model(&models.Transaction{}).
			Where("reversal_of_id = ?", original.ID).
			Count(&reversed).Error; err != nil {
			return err
		}
		if reversed > 0 {
			return ErrAlreadyReversed
		}

		return s.create(dbtx, reversal, mirrored, createOptions{allowInactiveAccounts: true})
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, nil, ErrAlreadyReversed
		}
		return nil, nil, err
	}

	return reversal, mirrored, nil
}

// oppositeEntryType returns the other side of an entry.
func oppositeEntryType(entryType models.EntryType) models.EntryType {
	if entryType == models.Debit {
		return models.Credit
	}
	return models.Debit
}
