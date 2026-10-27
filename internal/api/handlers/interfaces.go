package handlers

import (
	"time"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
)

// AccountService is the account behaviour the account handlers need.
// Handlers depend on this interface so tests can substitute a stub.
type AccountService interface {
	Create(account *models.Account) error
	GetByUserID(userID string, includeInactive bool) ([]models.Account, error)
	GetByID(id string) (*models.Account, error)
	Update(userID string, account *models.Account) error
	Delete(userID, accountID string) error
	GetBalance(accountID string) (float64, error)
}

// TransactionService is the transaction behaviour the transaction handlers need.
type TransactionService interface {
	Create(transaction *models.Transaction, entries []models.Entry) error
	GetByID(userID, id string) (*models.Transaction, []models.Entry, error)
	List(filter services.TransactionFilter) ([]models.Transaction, map[string][]models.Entry, int64, error)
	Reverse(userID, transactionID string) (*models.Transaction, []models.Entry, error)
}

// ReportService is the reporting behaviour the report handlers need.
type ReportService interface {
	TrialBalance(userID string) ([]services.TrialBalanceSection, error)
	IncomeStatement(userID string, start, end *time.Time) ([]services.IncomeStatementSection, error)
}
