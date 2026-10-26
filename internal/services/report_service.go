package services

import (
	"time"

	"gorm.io/gorm"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/utils"
)

// standardAccountOrder keeps statements in chart order rather than alphabetical.
const standardAccountOrder = `CASE a.type
	WHEN 'Asset' THEN 1
	WHEN 'Liability' THEN 2
	WHEN 'Equity' THEN 3
	WHEN 'Revenue' THEN 4
	WHEN 'Expense' THEN 5
	ELSE 6
END, a.name`

// ReportService builds financial statements from posted entries.
type ReportService struct {
	db *gorm.DB
}

// NewReportService creates a new instance of ReportService.
func NewReportService(db *gorm.DB) *ReportService {
	return &ReportService{db: db}
}

// TrialBalanceRow is one account's totals within a trial balance.
type TrialBalanceRow struct {
	AccountID string             `json:"account_id"`
	Name      string             `json:"name"`
	Type      models.AccountType `json:"type"`
	Debit     float64            `json:"debit"`
	Credit    float64            `json:"credit"`
	Balance   float64            `json:"balance"`
}

// TrialBalanceSection is the trial balance for one currency.
type TrialBalanceSection struct {
	Currency     string            `json:"currency"`
	Accounts     []TrialBalanceRow `json:"accounts"`
	TotalDebits  float64           `json:"total_debits"`
	TotalCredits float64           `json:"total_credits"`
	Balanced     bool              `json:"balanced"`
}

// IncomeStatementLine is one revenue or expense account in an income statement.
type IncomeStatementLine struct {
	AccountID string  `json:"account_id"`
	Name      string  `json:"name"`
	Amount    float64 `json:"amount"`
}

// IncomeStatementSection is the income statement for one currency.
type IncomeStatementSection struct {
	Currency      string                `json:"currency"`
	Revenue       []IncomeStatementLine `json:"revenue"`
	TotalRevenue  float64               `json:"total_revenue"`
	Expenses      []IncomeStatementLine `json:"expenses"`
	TotalExpenses float64               `json:"total_expenses"`
	NetIncome     float64               `json:"net_income"`
}

// accountTotals is the internal per-account aggregate in integer cents.
type accountTotals struct {
	AccountID   string             `gorm:"column:account_id"`
	Name        string             `gorm:"column:name"`
	Type        models.AccountType `gorm:"column:type"`
	Currency    string             `gorm:"column:currency"`
	DebitCents  int64              `gorm:"column:debit_cents"`
	CreditCents int64              `gorm:"column:credit_cents"`
}

// TrialBalance lists every account owned by the user with its debit and credit
// totals, grouped by currency. Each section reports whether it balances, which
// is the core check that the double-entry ledger is intact.
func (s *ReportService) TrialBalance(userID string) ([]TrialBalanceSection, error) {
	rows, err := s.accountTotals(userID, nil, nil, nil)
	if err != nil {
		return nil, err
	}

	sections := make([]TrialBalanceSection, 0)
	index := make(map[string]int)

	// Totals are accumulated in cents so the balanced check is exact.
	type centsTotal struct{ debits, credits int64 }
	totals := make(map[string]centsTotal)

	for _, row := range rows {
		position, ok := index[row.Currency]
		if !ok {
			position = len(sections)
			index[row.Currency] = position
			sections = append(sections, TrialBalanceSection{
				Currency: row.Currency,
				Accounts: make([]TrialBalanceRow, 0),
			})
		}

		total := totals[row.Currency]
		total.debits += row.DebitCents
		total.credits += row.CreditCents
		totals[row.Currency] = total

		section := &sections[position]
		section.Accounts = append(section.Accounts, TrialBalanceRow{
			AccountID: row.AccountID,
			Name:      row.Name,
			Type:      row.Type,
			Debit:     utils.FromCents(row.DebitCents),
			Credit:    utils.FromCents(row.CreditCents),
			Balance:   utils.FromCents(balanceInNormalDirection(row.Type, row.DebitCents, row.CreditCents)),
		})
	}

	for i := range sections {
		total := totals[sections[i].Currency]
		sections[i].TotalDebits = utils.FromCents(total.debits)
		sections[i].TotalCredits = utils.FromCents(total.credits)
		sections[i].Balanced = total.debits == total.credits
	}

	return sections, nil
}

// IncomeStatement summarises revenue and expenses between two dates, grouped by
// currency. EndDate is exclusive; a nil bound means no limit on that side.
func (s *ReportService) IncomeStatement(userID string, start, end *time.Time) ([]IncomeStatementSection, error) {
	rows, err := s.accountTotals(
		userID,
		[]models.AccountType{models.Revenue, models.Expense},
		start,
		end,
	)
	if err != nil {
		return nil, err
	}

	sections := make([]IncomeStatementSection, 0)
	index := make(map[string]int)

	for _, row := range rows {
		if row.DebitCents == 0 && row.CreditCents == 0 {
			continue
		}

		position, ok := index[row.Currency]
		if !ok {
			position = len(sections)
			index[row.Currency] = position
			sections = append(sections, IncomeStatementSection{
				Currency: row.Currency,
				Revenue:  make([]IncomeStatementLine, 0),
				Expenses: make([]IncomeStatementLine, 0),
			})
		}

		section := &sections[position]
		line := IncomeStatementLine{
			AccountID: row.AccountID,
			Name:      row.Name,
			Amount:    utils.FromCents(balanceInNormalDirection(row.Type, row.DebitCents, row.CreditCents)),
		}

		switch row.Type {
		case models.Revenue:
			section.Revenue = append(section.Revenue, line)
			section.TotalRevenue += line.Amount
		case models.Expense:
			section.Expenses = append(section.Expenses, line)
			section.TotalExpenses += line.Amount
		}
	}

	for i := range sections {
		sections[i].NetIncome = sections[i].TotalRevenue - sections[i].TotalExpenses
	}

	return sections, nil
}

// accountTotals aggregates debit and credit amounts per account, optionally
// restricted to account types and to a transaction date range.
func (s *ReportService) accountTotals(
	userID string,
	accountTypes []models.AccountType,
	start, end *time.Time,
) ([]accountTotals, error) {
	query := s.db.Table("accounts AS a").
		Select(`a.id AS account_id,
			a.name AS name,
			a.type AS type,
			a.currency AS currency,
			COALESCE(SUM(CASE WHEN e.type = ? THEN CAST(ROUND(e.amount * 100) AS INTEGER) ELSE 0 END), 0) AS debit_cents,
			COALESCE(SUM(CASE WHEN e.type = ? THEN CAST(ROUND(e.amount * 100) AS INTEGER) ELSE 0 END), 0) AS credit_cents`,
			models.Debit, models.Credit).
		Joins("LEFT JOIN entries e ON e.account_id = a.id").
		Joins("LEFT JOIN transactions t ON t.id = e.transaction_id").
		Where("a.user_id = ? AND a.deleted_at IS NULL", userID)

	if len(accountTypes) > 0 {
		query = query.Where("a.type IN ?", accountTypes)
	}
	if start != nil {
		query = query.Where("t.date >= ?", *start)
	}
	if end != nil {
		query = query.Where("t.date < ?", *end)
	}

	var rows []accountTotals
	err := query.
		Group("a.id, a.name, a.type, a.currency").
		Order(standardAccountOrder).
		Scan(&rows).Error

	return rows, err
}

// balanceInNormalDirection returns the balance in cents in the account's natural
// direction: debits increase assets and expenses, credits increase the rest.
func balanceInNormalDirection(accountType models.AccountType, debitCents, creditCents int64) int64 {
	switch accountType {
	case models.Asset, models.Expense:
		return debitCents - creditCents
	default:
		return creditCents - debitCents
	}
}
