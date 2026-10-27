package services_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

// balancedEntries returns a two-leg entry set between a debit and a credit account.
func balancedEntries(debitAccountID, creditAccountID string, amount float64) []models.Entry {
	return []models.Entry{
		{AccountID: debitAccountID, Type: models.Debit, Amount: amount},
		{AccountID: creditAccountID, Type: models.Credit, Amount: amount},
	}
}

func TestTransactionServiceCreateStoresBalancedTransaction(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	transaction := &models.Transaction{
		UserID:      user.ID,
		Description: "Cash sale",
	}
	entries := balancedEntries(cash.ID, revenue.ID, 125.5)

	if err := service.Create(transaction, entries); err != nil {
		t.Fatalf("create transaction: %v", err)
	}

	if transaction.ID == "" {
		t.Fatal("expected a generated transaction ID")
	}
	if transaction.Date.IsZero() {
		t.Fatal("expected the transaction date to default to now")
	}
	for _, entry := range entries {
		if entry.ID == "" {
			t.Fatal("expected a generated entry ID")
		}
		if entry.TransactionID != transaction.ID {
			t.Fatalf("expected entry to link to %q, got %q", transaction.ID, entry.TransactionID)
		}
	}

	var storedEntries int64
	db.Model(&models.Entry{}).Where("transaction_id = ?", transaction.ID).Count(&storedEntries)
	if storedEntries != 2 {
		t.Fatalf("expected 2 stored entries, got %d", storedEntries)
	}

	// The asset account balance should reflect the debit.
	balance, err := services.NewAccountService(db).GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 125.5 {
		t.Fatalf("expected balance 125.5, got %v", balance)
	}
}

func TestTransactionServiceCreateRejectsUnbalanced(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	transaction := &models.Transaction{UserID: user.ID}
	entries := []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 100},
		{AccountID: revenue.ID, Type: models.Credit, Amount: 99.99},
	}

	err := service.Create(transaction, entries)
	if !errors.Is(err, services.ErrUnbalanced) {
		t.Fatalf("expected ErrUnbalanced, got %v", err)
	}

	var transactions int64
	db.Model(&models.Transaction{}).Count(&transactions)
	if transactions != 0 {
		t.Fatalf("expected no transaction to be stored, found %d", transactions)
	}
}

func TestTransactionServiceCreateValidation(t *testing.T) {
	db := testutil.NewDB(t)
	owner := createUser(t, db, "owner@example.com")
	other := createUser(t, db, "other@example.com")
	cash := createAccount(t, db, owner.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, owner.ID, "Sales", models.Revenue)
	foreign := createAccount(t, db, other.ID, "Other cash", models.Asset)
	service := services.NewTransactionService(db)

	tests := []struct {
		name    string
		entries []models.Entry
		want    error
	}{
		{
			name:    "too few entries",
			entries: []models.Entry{{AccountID: cash.ID, Type: models.Debit, Amount: 10}},
			want:    services.ErrTooFewEntries,
		},
		{
			name: "missing account",
			entries: []models.Entry{
				{Type: models.Debit, Amount: 10},
				{AccountID: revenue.ID, Type: models.Credit, Amount: 10},
			},
			want: services.ErrMissingAccount,
		},
		{
			name: "invalid entry type",
			entries: []models.Entry{
				{AccountID: cash.ID, Type: models.EntryType("Nonsense"), Amount: 10},
				{AccountID: revenue.ID, Type: models.Credit, Amount: 10},
			},
			want: services.ErrInvalidEntryType,
		},
		{
			name: "non positive amount",
			entries: []models.Entry{
				{AccountID: cash.ID, Type: models.Debit, Amount: 0},
				{AccountID: revenue.ID, Type: models.Credit, Amount: 0},
			},
			want: services.ErrInvalidAmount,
		},
		{
			name:    "account owned by another user",
			entries: balancedEntries(foreign.ID, revenue.ID, 10),
			want:    services.ErrAccountNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := service.Create(&models.Transaction{UserID: owner.ID}, tt.entries)
			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}

	var transactions int64
	db.Model(&models.Transaction{}).Count(&transactions)
	if transactions != 0 {
		t.Fatalf("expected no transaction to be stored, found %d", transactions)
	}
}

func TestTransactionServiceGetByIDAndUserID(t *testing.T) {
	db := testutil.NewDB(t)
	owner := createUser(t, db, "owner@example.com")
	other := createUser(t, db, "other@example.com")
	cash := createAccount(t, db, owner.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, owner.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	first := &models.Transaction{UserID: owner.ID, Description: "first"}
	if err := service.Create(first, balancedEntries(cash.ID, revenue.ID, 10)); err != nil {
		t.Fatalf("create first transaction: %v", err)
	}
	second := &models.Transaction{UserID: owner.ID, Description: "second"}
	if err := service.Create(second, balancedEntries(revenue.ID, cash.ID, 5)); err != nil {
		t.Fatalf("create second transaction: %v", err)
	}

	transaction, entries, err := service.GetByID(owner.ID, first.ID)
	if err != nil {
		t.Fatalf("get transaction: %v", err)
	}
	if transaction.Description != "first" || len(entries) != 2 {
		t.Fatalf("unexpected transaction result: %+v / %+v", transaction, entries)
	}

	if _, _, err := service.GetByID(other.ID, first.ID); !errors.Is(err, services.ErrTransactionNotFound) {
		t.Fatalf("expected ErrTransactionNotFound for another user, got %v", err)
	}

	transactions, grouped, total, err := service.List(services.TransactionFilter{
		UserID: owner.ID, Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("list transactions: %v", err)
	}
	if len(transactions) != 2 || total != 2 {
		t.Fatalf("expected 2 transactions, got %d (total %d)", len(transactions), total)
	}
	for _, transaction := range transactions {
		if len(grouped[transaction.ID]) != 2 {
			t.Fatalf("expected 2 entries for %q, got %d", transaction.ID, len(grouped[transaction.ID]))
		}
	}

	otherTransactions, otherEntries, otherTotal, err := service.List(services.TransactionFilter{
		UserID: other.ID, Page: 1, PageSize: 20,
	})
	if err != nil || len(otherTransactions) != 0 || len(otherEntries) != 0 || otherTotal != 0 {
		t.Fatalf("expected no transactions for another user, got %v / %v / %d / %v", otherTransactions, otherEntries, otherTotal, err)
	}
}

func TestTransactionServiceListPaginationAndDateFilter(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	dated := []struct {
		date        time.Time
		description string
	}{
		{time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC), "january"},
		{time.Date(2026, 2, 10, 10, 0, 0, 0, time.UTC), "february"},
		{time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC), "march"},
	}

	for _, item := range dated {
		transaction := &models.Transaction{
			UserID:      user.ID,
			Description: item.description,
			Date:        item.date,
		}
		if err := service.Create(transaction, balancedEntries(cash.ID, revenue.ID, 10)); err != nil {
			t.Fatalf("create %s transaction: %v", item.description, err)
		}
	}

	// Newest first, page size 2.
	firstPage, grouped, total, err := service.List(services.TransactionFilter{
		UserID: user.ID, Page: 1, PageSize: 2,
	})
	if err != nil {
		t.Fatalf("list first page: %v", err)
	}
	if len(firstPage) != 2 || total != 3 {
		t.Fatalf("expected 2 of 3 transactions, got %d of %d", len(firstPage), total)
	}
	if !firstPage[0].Date.Equal(dated[2].date) || !firstPage[1].Date.Equal(dated[1].date) {
		t.Fatalf("expected newest first, got %+v", firstPage)
	}
	for _, transaction := range firstPage {
		if len(grouped[transaction.ID]) != 2 {
			t.Fatalf("expected 2 entries for %q, got %d", transaction.ID, len(grouped[transaction.ID]))
		}
	}

	secondPage, _, total, err := service.List(services.TransactionFilter{
		UserID: user.ID, Page: 2, PageSize: 2,
	})
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}
	if len(secondPage) != 1 || total != 3 || secondPage[0].Description != "january" {
		t.Fatalf("unexpected second page: %+v (total %d)", secondPage, total)
	}

	beyondLastPage, _, total, err := service.List(services.TransactionFilter{
		UserID: user.ID, Page: 5, PageSize: 2,
	})
	if err != nil {
		t.Fatalf("list beyond last page: %v", err)
	}
	if len(beyondLastPage) != 0 || total != 3 {
		t.Fatalf("expected an empty page with total 3, got %d (total %d)", len(beyondLastPage), total)
	}

	februaryStart := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	marchStart := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	sinceFebruary, _, total, err := service.List(services.TransactionFilter{
		UserID: user.ID, StartDate: &februaryStart, Page: 1, PageSize: 10,
	})
	if err != nil || len(sinceFebruary) != 2 || total != 2 {
		t.Fatalf("expected 2 transactions from February on, got %d (total %d, err %v)", len(sinceFebruary), total, err)
	}

	untilMarch, _, total, err := service.List(services.TransactionFilter{
		UserID: user.ID, EndDate: &marchStart, Page: 1, PageSize: 10,
	})
	if err != nil || len(untilMarch) != 2 || total != 2 {
		t.Fatalf("expected 2 transactions before March, got %d (total %d, err %v)", len(untilMarch), total, err)
	}

	februaryOnly, _, total, err := service.List(services.TransactionFilter{
		UserID: user.ID, StartDate: &februaryStart, EndDate: &marchStart, Page: 1, PageSize: 10,
	})
	if err != nil || len(februaryOnly) != 1 || total != 1 || februaryOnly[0].Description != "february" {
		t.Fatalf("expected only the February transaction, got %+v (total %d, err %v)", februaryOnly, total, err)
	}
}

func TestTransactionServiceReverse(t *testing.T) {
	db := testutil.NewDB(t)
	owner := createUser(t, db, "owner@example.com")
	other := createUser(t, db, "other@example.com")
	cash := createAccount(t, db, owner.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, owner.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	original := &models.Transaction{UserID: owner.ID, Description: "Cash sale"}
	if err := service.Create(original, balancedEntries(cash.ID, revenue.ID, 100)); err != nil {
		t.Fatalf("create original transaction: %v", err)
	}

	reversal, mirrored, err := service.Reverse(owner.ID, original.ID)
	if err != nil {
		t.Fatalf("reverse transaction: %v", err)
	}
	if reversal.ID == "" || reversal.ReversalOfID == nil || *reversal.ReversalOfID != original.ID {
		t.Fatalf("expected the reversal to link to the original, got %+v", reversal)
	}
	if len(mirrored) != 2 {
		t.Fatalf("expected 2 mirrored entries, got %d", len(mirrored))
	}

	for _, entry := range mirrored {
		if entry.TransactionID != reversal.ID {
			t.Fatalf("expected the entry to belong to the reversal, got %+v", entry)
		}
		switch entry.AccountID {
		case cash.ID:
			if entry.Type != models.Credit {
				t.Fatalf("expected the cash entry to be credited, got %q", entry.Type)
			}
		case revenue.ID:
			if entry.Type != models.Debit {
				t.Fatalf("expected the revenue entry to be debited, got %q", entry.Type)
			}
		default:
			t.Fatalf("unexpected account in mirrored entry: %+v", entry)
		}
	}

	// The reversal cancels both balances and leaves the original untouched.
	for _, account := range []models.Account{cash, revenue} {
		balance, err := services.NewAccountService(db).GetBalance(account.ID)
		if err != nil {
			t.Fatalf("get balance for %q: %v", account.Name, err)
		}
		if balance != 0 {
			t.Fatalf("expected %q balance 0 after reversal, got %v", account.Name, balance)
		}
	}
	if _, originalEntries, err := service.GetByID(owner.ID, original.ID); err != nil || len(originalEntries) != 2 {
		t.Fatalf("expected the original to keep its entries, got %d (err %v)", len(originalEntries), err)
	}

	// A transaction can only be reversed once.
	if _, _, err := service.Reverse(owner.ID, original.ID); !errors.Is(err, services.ErrAlreadyReversed) {
		t.Fatalf("expected ErrAlreadyReversed, got %v", err)
	}

	// Another user's transaction cannot be reversed.
	otherCash := createAccount(t, db, other.ID, "Other cash", models.Asset)
	otherRevenue := createAccount(t, db, other.ID, "Other sales", models.Revenue)
	foreign := &models.Transaction{UserID: other.ID}
	if err := service.Create(foreign, balancedEntries(otherCash.ID, otherRevenue.ID, 5)); err != nil {
		t.Fatalf("create foreign transaction: %v", err)
	}
	if _, _, err := service.Reverse(owner.ID, foreign.ID); !errors.Is(err, services.ErrTransactionNotFound) {
		t.Fatalf("expected ErrTransactionNotFound, got %v", err)
	}
}

func TestTransactionServiceAmountPrecision(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	tests := []struct {
		name   string
		amount float64
		want   error
	}{
		{name: "sub cent", amount: 10.001, want: services.ErrSubCentAmount},
		{name: "too large", amount: 1e14, want: services.ErrAmountTooLarge},
		{name: "zero", amount: 0, want: services.ErrInvalidAmount},
		{name: "negative", amount: -10, want: services.ErrInvalidAmount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := []models.Entry{
				{AccountID: cash.ID, Type: models.Debit, Amount: tt.amount},
				{AccountID: revenue.ID, Type: models.Credit, Amount: tt.amount},
			}

			err := service.Create(&models.Transaction{UserID: user.ID}, entries)
			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestTransactionServiceBalancesCentsExactly(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	transaction := &models.Transaction{UserID: user.ID}
	entries := []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 0.1},
		{AccountID: cash.ID, Type: models.Debit, Amount: 0.2},
		{AccountID: revenue.ID, Type: models.Credit, Amount: 0.3},
	}

	if err := service.Create(transaction, entries); err != nil {
		t.Fatalf("create transaction: %v", err)
	}

	balance, err := services.NewAccountService(db).GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 0.3 {
		t.Fatalf("expected balance 0.3, got %v", balance)
	}
}

func TestTransactionServiceRejectsCurrencyMismatch(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	accountService := services.NewAccountService(db)

	euroSales := &models.Account{
		UserID:   user.ID,
		Name:     "Euro sales",
		Type:     models.Revenue,
		Currency: "EUR",
	}
	if err := accountService.Create(euroSales); err != nil {
		t.Fatalf("create euro account: %v", err)
	}

	entries := []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 10},
		{AccountID: euroSales.ID, Type: models.Credit, Amount: 10},
	}

	err := services.NewTransactionService(db).Create(&models.Transaction{UserID: user.ID}, entries)
	if !errors.Is(err, services.ErrCurrencyMismatch) {
		t.Fatalf("expected ErrCurrencyMismatch, got %v", err)
	}
}

func TestTransactionServiceReverseWithInactiveAccount(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	accountService := services.NewAccountService(db)
	service := services.NewTransactionService(db)

	original := &models.Transaction{UserID: user.ID, Description: "Cash sale"}
	if err := service.Create(original, balancedEntries(cash.ID, revenue.ID, 100)); err != nil {
		t.Fatalf("create original transaction: %v", err)
	}

	// Deactivate the account that carries the posting.
	inactive := cash
	inactive.IsActive = false
	if err := accountService.Update(user.ID, &inactive); err != nil {
		t.Fatalf("deactivate account: %v", err)
	}

	// New postings against an inactive account are refused.
	if err := service.Create(&models.Transaction{UserID: user.ID}, balancedEntries(cash.ID, revenue.ID, 1)); !errors.Is(err, services.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound for an inactive account, got %v", err)
	}

	// The original posting can still be reversed, and the balance returns to zero.
	if _, _, err := service.Reverse(user.ID, original.ID); err != nil {
		t.Fatalf("reverse with inactive account: %v", err)
	}

	balance, err := accountService.GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 0 {
		t.Fatalf("expected a zero balance after reversal, got %v", balance)
	}
}

func TestTransactionServiceConcurrentReversals(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	original := &models.Transaction{UserID: user.ID, Description: "sale"}
	if err := service.Create(original, balancedEntries(cash.ID, revenue.ID, 100)); err != nil {
		t.Fatalf("create transaction: %v", err)
	}

	const attempts = 8
	results := make([]error, attempts)

	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, _, results[index] = service.Reverse(user.ID, original.ID)
		}(i)
	}
	wg.Wait()

	succeeded, rejected := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, services.ErrAlreadyReversed):
			rejected++
		default:
			t.Fatalf("unexpected reversal error: %v", err)
		}
	}
	if succeeded != 1 || rejected != attempts-1 {
		t.Fatalf("expected exactly one successful reversal, got %d succeeded and %d rejected", succeeded, rejected)
	}

	var storedReversals int64
	if err := db.Model(&models.Transaction{}).
		Where("reversal_of_id = ?", original.ID).
		Count(&storedReversals).Error; err != nil {
		t.Fatalf("count reversals: %v", err)
	}
	if storedReversals != 1 {
		t.Fatalf("expected 1 stored reversal, got %d", storedReversals)
	}

	balance, err := services.NewAccountService(db).GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 0 {
		t.Fatalf("expected a zero balance after concurrent reversal attempts, got %v", balance)
	}
}

func TestTransactionServiceConcurrentPostings(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	revenue := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	const postings = 25
	results := make([]error, postings)

	var wg sync.WaitGroup
	for i := 0; i < postings; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index] = service.Create(
				&models.Transaction{UserID: user.ID},
				balancedEntries(cash.ID, revenue.ID, 0.01),
			)
		}(i)
	}
	wg.Wait()

	for index, err := range results {
		if err != nil {
			t.Fatalf("concurrent posting %d failed: %v", index, err)
		}
	}

	balance, err := services.NewAccountService(db).GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 0.25 {
		t.Fatalf("expected 25 cents, got %v", balance)
	}

	var stored int64
	if err := db.Model(&models.Transaction{}).Count(&stored).Error; err != nil {
		t.Fatalf("count transactions: %v", err)
	}
	if stored != postings {
		t.Fatalf("expected %d stored transactions, got %d", postings, stored)
	}
}
