package services

import (
	"errors"
	"strings"

	"gorm.io/gorm"
)

// Domain errors returned by the services. Handlers map these to HTTP status
// codes, so they must stay distinguishable from unexpected database errors.

// Account errors.
var (
	ErrAccountNotFound       = errors.New("account not found")
	ErrInvalidAccountType    = errors.New("invalid account type")
	ErrInvalidAccountName    = errors.New("account name is required")
	ErrInvalidCurrency       = errors.New("currency must be a three-letter code")
	ErrAccountHasEntries     = errors.New("account has posted entries and cannot be deleted")
	ErrAccountTypeLocked     = errors.New("account type cannot change while the account has entries")
	ErrAccountCurrencyLocked = errors.New("account currency cannot change while the account has entries")
)

// Transaction errors.
var (
	ErrTransactionNotFound = errors.New("transaction not found")
	ErrTooFewEntries       = errors.New("transaction must have at least two entries")
	ErrTooManyEntries      = errors.New("transaction has too many entries")
	ErrMissingAccount      = errors.New("each entry must reference an account")
	ErrInvalidEntryType    = errors.New("invalid entry type")
	ErrInvalidAmount       = errors.New("entry amount must be greater than zero")
	ErrSubCentAmount       = errors.New("entry amount must be a multiple of 0.01")
	ErrAmountTooLarge      = errors.New("entry amount is too large")
	ErrUnbalanced          = errors.New("transaction is not balanced: total debits must equal total credits")
	ErrCurrencyMismatch    = errors.New("all accounts in a transaction must use the same currency")
	ErrAlreadyReversed     = errors.New("transaction has already been reversed")
	ErrInvalidDateRange    = errors.New("start_date must be before end_date")
)

// Authentication errors.
var (
	ErrEmailTaken = errors.New("an account with this email already exists")
)

// isUniqueViolation reports whether err is a unique constraint violation.
// GORM only translates these when TranslateError is enabled, so the SQLite
// message is also matched; it is the driver this application uses.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
