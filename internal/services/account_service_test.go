package services_test

import (
	"errors"
	"testing"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

func TestAccountServiceCreate(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	service := services.NewAccountService(db)

	account := &models.Account{
		UserID: user.ID,
		Name:   "  Cash  ",
		Type:   models.Asset,
	}

	if err := service.Create(account); err != nil {
		t.Fatalf("create account: %v", err)
	}
	if account.ID == "" {
		t.Fatal("expected a generated account ID")
	}
	if account.Currency != "USD" {
		t.Fatalf("expected default currency USD, got %q", account.Currency)
	}
	if account.Name != "Cash" {
		t.Fatalf("expected the name to be trimmed, got %q", account.Name)
	}

	stored, err := service.GetByID(account.ID)
	if err != nil {
		t.Fatalf("get account: %v", err)
	}
	if stored.Name != "Cash" || stored.Type != models.Asset || stored.UserID != user.ID {
		t.Fatalf("unexpected stored account: %+v", stored)
	}
}

func TestAccountServiceCreateValidation(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	service := services.NewAccountService(db)

	tests := []struct {
		name    string
		account models.Account
		want    error
	}{
		{
			name:    "invalid type",
			account: models.Account{Name: "Weird", Type: models.AccountType("Nonsense")},
			want:    services.ErrInvalidAccountType,
		},
		{
			name:    "blank name",
			account: models.Account{Name: "   ", Type: models.Asset},
			want:    services.ErrInvalidAccountName,
		},
		{
			name:    "long currency",
			account: models.Account{Name: "Cash", Type: models.Asset, Currency: "EURO"},
			want:    services.ErrInvalidCurrency,
		},
		{
			name:    "non letter currency",
			account: models.Account{Name: "Cash", Type: models.Asset, Currency: "U5D"},
			want:    services.ErrInvalidCurrency,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := tt.account
			account.UserID = user.ID

			if err := service.Create(&account); !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}

	var count int64
	db.Model(&models.Account{}).Count(&count)
	if count != 0 {
		t.Fatalf("expected no account to be stored, found %d", count)
	}
}

func TestAccountServiceCreateNormalizesCurrency(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")

	account := &models.Account{
		UserID:   user.ID,
		Name:     "Euro cash",
		Type:     models.Asset,
		Currency: " eur ",
	}
	if err := services.NewAccountService(db).Create(account); err != nil {
		t.Fatalf("create account: %v", err)
	}
	if account.Currency != "EUR" {
		t.Fatalf("expected the currency to be normalised to EUR, got %q", account.Currency)
	}
}

func TestAccountServiceGetByIDNotFound(t *testing.T) {
	db := testutil.NewDB(t)
	service := services.NewAccountService(db)

	if _, err := service.GetByID("does-not-exist"); !errors.Is(err, services.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound, got %v", err)
	}
}

func TestAccountServiceUpdate(t *testing.T) {
	db := testutil.NewDB(t)
	owner := createUser(t, db, "owner@example.com")
	other := createUser(t, db, "other@example.com")
	account := createAccount(t, db, owner.ID, "Cash", models.Asset)
	service := services.NewAccountService(db)

	updated := &models.Account{
		ID:          account.ID,
		UserID:      owner.ID,
		Name:        " Petty cash ",
		Type:        models.Asset,
		Description: "cash drawer",
		Currency:    "eur",
		IsActive:    true,
	}
	if err := service.Update(owner.ID, updated); err != nil {
		t.Fatalf("update account: %v", err)
	}
	if updated.Name != "Petty cash" || updated.Currency != "EUR" {
		t.Fatalf("expected normalised updates, got %+v", updated)
	}

	stored, err := service.GetByID(account.ID)
	if err != nil {
		t.Fatalf("get account: %v", err)
	}
	if stored.Name != "Petty cash" || stored.Currency != "EUR" || stored.Description != "cash drawer" {
		t.Fatalf("unexpected stored account: %+v", stored)
	}

	// Another user cannot update the account.
	if err := service.Update(other.ID, updated); !errors.Is(err, services.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound for another user, got %v", err)
	}
}

func TestAccountServiceUpdateValidation(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	account := createAccount(t, db, user.ID, "Cash", models.Asset)
	service := services.NewAccountService(db)

	tests := []struct {
		name   string
		change func(*models.Account)
		want   error
	}{
		{"invalid type", func(a *models.Account) { a.Type = "Nonsense" }, services.ErrInvalidAccountType},
		{"blank name", func(a *models.Account) { a.Name = "  " }, services.ErrInvalidAccountName},
		{"invalid currency", func(a *models.Account) { a.Currency = "EURO" }, services.ErrInvalidCurrency},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidate := account
			tt.change(&candidate)

			if err := service.Update(user.ID, &candidate); !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestAccountServiceUpdateLocksTypeAndCurrencyWithEntries(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	account := createAccount(t, db, user.ID, "Cash", models.Asset)
	service := services.NewAccountService(db)

	postEntries(t, db, user.ID, []models.Entry{
		{AccountID: account.ID, Type: models.Debit, Amount: 10},
	})

	typeChange := account
	typeChange.Type = models.Expense
	if err := service.Update(user.ID, &typeChange); !errors.Is(err, services.ErrAccountTypeLocked) {
		t.Fatalf("expected ErrAccountTypeLocked, got %v", err)
	}

	currencyChange := account
	currencyChange.Currency = "EUR"
	if err := service.Update(user.ID, &currencyChange); !errors.Is(err, services.ErrAccountCurrencyLocked) {
		t.Fatalf("expected ErrAccountCurrencyLocked, got %v", err)
	}

	// A rename that keeps type and currency is allowed, and so is deactivation.
	rename := account
	rename.Name = "Cash on hand"
	rename.IsActive = false
	if err := service.Update(user.ID, &rename); err != nil {
		t.Fatalf("rename account: %v", err)
	}

	stored, err := service.GetByID(account.ID)
	if err != nil {
		t.Fatalf("get account: %v", err)
	}
	if stored.Name != "Cash on hand" || stored.IsActive {
		t.Fatalf("expected the rename and deactivation to apply, got %+v", stored)
	}
}

func TestAccountServiceDeleteRules(t *testing.T) {
	db := testutil.NewDB(t)
	owner := createUser(t, db, "owner@example.com")
	other := createUser(t, db, "other@example.com")
	service := services.NewAccountService(db)

	unused := createAccount(t, db, owner.ID, "Unused", models.Asset)
	if err := service.Delete(owner.ID, unused.ID); err != nil {
		t.Fatalf("delete unused account: %v", err)
	}
	if _, err := service.GetByID(unused.ID); !errors.Is(err, services.ErrAccountNotFound) {
		t.Fatalf("expected the deleted account to be hidden, got %v", err)
	}

	used := createAccount(t, db, owner.ID, "Used", models.Asset)
	postEntries(t, db, owner.ID, []models.Entry{
		{AccountID: used.ID, Type: models.Debit, Amount: 5},
	})
	if err := service.Delete(owner.ID, used.ID); !errors.Is(err, services.ErrAccountHasEntries) {
		t.Fatalf("expected ErrAccountHasEntries, got %v", err)
	}

	foreign := createAccount(t, db, other.ID, "Foreign", models.Asset)
	if err := service.Delete(owner.ID, foreign.ID); !errors.Is(err, services.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound for another user's account, got %v", err)
	}
}

func TestAccountServiceGetByUserIDSkipsDeletedAccounts(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	service := services.NewAccountService(db)

	kept := createAccount(t, db, user.ID, "Kept", models.Asset)
	deleted := createAccount(t, db, user.ID, "Deleted", models.Asset)

	if err := service.Delete(user.ID, deleted.ID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	accounts, err := service.GetByUserID(user.ID, false)
	if err != nil {
		t.Fatalf("list accounts: %v", err)
	}
	if len(accounts) != 1 || accounts[0].ID != kept.ID {
		t.Fatalf("expected only the active account, got %+v", accounts)
	}
}

func TestAccountServiceGetBalance(t *testing.T) {
	tests := []struct {
		name        string
		accountType models.AccountType
		debits      float64
		credits     float64
		want        float64
	}{
		{name: "asset", accountType: models.Asset, debits: 100, credits: 40, want: 60},
		{name: "expense", accountType: models.Expense, debits: 30, credits: 5, want: 25},
		{name: "liability", accountType: models.Liability, debits: 100, credits: 250, want: 150},
		{name: "equity", accountType: models.Equity, debits: 20, credits: 120, want: 100},
		{name: "revenue", accountType: models.Revenue, debits: 10, credits: 90, want: 80},
		{name: "no entries", accountType: models.Asset, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testutil.NewDB(t)
			user := createUser(t, db, "owner@example.com")
			account := createAccount(t, db, user.ID, "Account", tt.accountType)

			entries := make([]models.Entry, 0, 2)
			if tt.debits > 0 {
				entries = append(entries, models.Entry{
					AccountID: account.ID,
					Type:      models.Debit,
					Amount:    tt.debits,
				})
			}
			if tt.credits > 0 {
				entries = append(entries, models.Entry{
					AccountID: account.ID,
					Type:      models.Credit,
					Amount:    tt.credits,
				})
			}
			if len(entries) > 0 {
				postEntries(t, db, user.ID, entries)
			}

			balance, err := services.NewAccountService(db).GetBalance(account.ID)
			if err != nil {
				t.Fatalf("get balance: %v", err)
			}
			if balance != tt.want {
				t.Fatalf("expected balance %v, got %v", tt.want, balance)
			}
		})
	}
}

func TestAccountServiceGetBalanceAvoidsFloatDrift(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	account := createAccount(t, db, user.ID, "Cash", models.Asset)

	postEntries(t, db, user.ID, []models.Entry{
		{AccountID: account.ID, Type: models.Debit, Amount: 0.1},
		{AccountID: account.ID, Type: models.Debit, Amount: 0.2},
	})

	balance, err := services.NewAccountService(db).GetBalance(account.ID)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if balance != 0.3 {
		t.Fatalf("expected 0.3 without float drift, got %v", balance)
	}
}

func TestAccountServiceGetBalanceUnknownAccount(t *testing.T) {
	db := testutil.NewDB(t)
	_, err := services.NewAccountService(db).GetBalance("missing")
	if !errors.Is(err, services.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound, got %v", err)
	}
}
