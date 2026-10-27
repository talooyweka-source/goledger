package services_test

import (
	"testing"
	"time"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

func addAccount(t *testing.T, service *services.AccountService, userID, name string, accountType models.AccountType, currency string) models.Account {
	t.Helper()

	account := &models.Account{
		UserID:   userID,
		Name:     name,
		Type:     accountType,
		Currency: currency,
	}
	if err := service.Create(account); err != nil {
		t.Fatalf("create %s account: %v", name, err)
	}
	return *account
}

func TestReportServiceTrialBalance(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	other := createUser(t, db, "other@example.com")
	accountService := services.NewAccountService(db)
	transactionService := services.NewTransactionService(db)

	cash := addAccount(t, accountService, user.ID, "Cash", models.Asset, "USD")
	bank := addAccount(t, accountService, user.ID, "Bank", models.Asset, "USD")
	sales := addAccount(t, accountService, user.ID, "Sales", models.Revenue, "USD")
	unused := addAccount(t, accountService, user.ID, "Unused equity", models.Equity, "USD")
	euroCash := addAccount(t, accountService, user.ID, "Euro cash", models.Asset, "EUR")
	euroSales := addAccount(t, accountService, user.ID, "Euro sales", models.Revenue, "EUR")
	foreign := createAccount(t, db, other.ID, "Other cash", models.Asset)

	post := func(entries []models.Entry) {
		t.Helper()
		if err := transactionService.Create(&models.Transaction{UserID: user.ID}, entries); err != nil {
			t.Fatalf("post transaction: %v", err)
		}
	}

	post([]models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 100},
		{AccountID: sales.ID, Type: models.Credit, Amount: 100},
	})
	post([]models.Entry{
		{AccountID: bank.ID, Type: models.Debit, Amount: 40},
		{AccountID: sales.ID, Type: models.Credit, Amount: 40},
	})
	post([]models.Entry{
		{AccountID: cash.ID, Type: models.Credit, Amount: 30},
		{AccountID: sales.ID, Type: models.Debit, Amount: 30},
	})
	post([]models.Entry{
		{AccountID: euroCash.ID, Type: models.Debit, Amount: 20},
		{AccountID: euroSales.ID, Type: models.Credit, Amount: 20},
	})
	// Another user's postings must never show up in this report.
	if err := transactionService.Create(&models.Transaction{UserID: other.ID}, []models.Entry{
		{AccountID: foreign.ID, Type: models.Debit, Amount: 999},
		{AccountID: foreign.ID, Type: models.Credit, Amount: 999},
	}); err != nil {
		t.Fatalf("post foreign transaction: %v", err)
	}

	sections, err := services.NewReportService(db).TrialBalance(user.ID)
	if err != nil {
		t.Fatalf("build trial balance: %v", err)
	}
	if len(sections) != 2 {
		t.Fatalf("expected one section per currency, got %d", len(sections))
	}

	byCurrency := make(map[string]services.TrialBalanceSection, len(sections))
	for _, section := range sections {
		byCurrency[section.Currency] = section
	}

	usd, ok := byCurrency["USD"]
	if !ok {
		t.Fatal("expected a USD section")
	}
	if !usd.Balanced {
		t.Fatal("expected the USD trial balance to be balanced")
	}
	if usd.TotalDebits != 170 || usd.TotalCredits != 170 {
		t.Fatalf("expected USD totals of 170, got %v debit and %v credit", usd.TotalDebits, usd.TotalCredits)
	}

	usdRows := make(map[string]services.TrialBalanceRow, len(usd.Accounts))
	for _, row := range usd.Accounts {
		usdRows[row.AccountID] = row
	}

	expectedBalances := map[string]float64{
		cash.ID:   70,
		bank.ID:   40,
		sales.ID:  110,
		unused.ID: 0,
	}
	for accountID, want := range expectedBalances {
		row, ok := usdRows[accountID]
		if !ok {
			t.Fatalf("expected account %q in the USD trial balance", accountID)
		}
		if row.Balance != want {
			t.Fatalf("expected balance %v for %q, got %v", want, row.Name, row.Balance)
		}
	}
	if _, ok := usdRows[foreign.ID]; ok {
		t.Fatal("another user's account leaked into the trial balance")
	}

	eur, ok := byCurrency["EUR"]
	if !ok {
		t.Fatal("expected a EUR section")
	}
	if !eur.Balanced || eur.TotalDebits != 20 || eur.TotalCredits != 20 {
		t.Fatalf("unexpected EUR section: %+v", eur)
	}
	if len(eur.Accounts) != 2 {
		t.Fatalf("expected 2 EUR accounts, got %d", len(eur.Accounts))
	}
}

func TestReportServiceIncomeStatement(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	accountService := services.NewAccountService(db)
	transactionService := services.NewTransactionService(db)

	cash := addAccount(t, accountService, user.ID, "Cash", models.Asset, "USD")
	sales := addAccount(t, accountService, user.ID, "Sales", models.Revenue, "USD")
	rent := addAccount(t, accountService, user.ID, "Rent", models.Expense, "USD")
	euroCash := addAccount(t, accountService, user.ID, "Euro cash", models.Asset, "EUR")
	euroSales := addAccount(t, accountService, user.ID, "Euro sales", models.Revenue, "EUR")

	post := func(date time.Time, entries []models.Entry) {
		t.Helper()
		transaction := &models.Transaction{UserID: user.ID, Date: date}
		if err := transactionService.Create(transaction, entries); err != nil {
			t.Fatalf("post transaction: %v", err)
		}
	}

	post(time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 200},
		{AccountID: sales.ID, Type: models.Credit, Amount: 200},
	})
	post(time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC), []models.Entry{
		{AccountID: rent.ID, Type: models.Debit, Amount: 50},
		{AccountID: cash.ID, Type: models.Credit, Amount: 50},
	})
	post(time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC), []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 75},
		{AccountID: sales.ID, Type: models.Credit, Amount: 75},
	})
	post(time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC), []models.Entry{
		{AccountID: euroCash.ID, Type: models.Debit, Amount: 30},
		{AccountID: euroSales.ID, Type: models.Credit, Amount: 30},
	})

	service := services.NewReportService(db)

	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)

	sections, err := service.IncomeStatement(user.ID, &start, &end)
	if err != nil {
		t.Fatalf("build income statement: %v", err)
	}
	if len(sections) != 2 {
		t.Fatalf("expected one section per currency, got %d", len(sections))
	}

	byCurrency := make(map[string]services.IncomeStatementSection, len(sections))
	for _, section := range sections {
		byCurrency[section.Currency] = section
	}

	usd := byCurrency["USD"]
	if usd.TotalRevenue != 275 || usd.TotalExpenses != 50 || usd.NetIncome != 225 {
		t.Fatalf("unexpected USD income statement: %+v", usd)
	}
	if len(usd.Revenue) != 1 || usd.Revenue[0].Name != "Sales" {
		t.Fatalf("unexpected USD revenue lines: %+v", usd.Revenue)
	}
	if len(usd.Expenses) != 1 || usd.Expenses[0].Name != "Rent" {
		t.Fatalf("unexpected USD expense lines: %+v", usd.Expenses)
	}

	eur := byCurrency["EUR"]
	if eur.TotalRevenue != 30 || eur.TotalExpenses != 0 || eur.NetIncome != 30 {
		t.Fatalf("unexpected EUR income statement: %+v", eur)
	}

	// February only: revenue was in January and March, rent in February.
	febStart := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	marStart := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	february, err := service.IncomeStatement(user.ID, &febStart, &marStart)
	if err != nil {
		t.Fatalf("build February income statement: %v", err)
	}
	if len(february) != 1 || february[0].Currency != "USD" {
		t.Fatalf("expected only a USD section for February, got %+v", february)
	}
	if february[0].TotalRevenue != 0 || february[0].TotalExpenses != 50 || february[0].NetIncome != -50 {
		t.Fatalf("unexpected February income statement: %+v", february[0])
	}

	// A period with no postings produces no sections.
	aprilStart := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	aprilEnd := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	empty, err := service.IncomeStatement(user.ID, &aprilStart, &aprilEnd)
	if err != nil {
		t.Fatalf("build empty income statement: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected no sections for an empty period, got %+v", empty)
	}
}
