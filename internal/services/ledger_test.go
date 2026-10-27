package services_test

import (
	"errors"
	"testing"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

func TestLedgerSumsManySmallPostingsExactly(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	sales := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)
	accountService := services.NewAccountService(db)

	const postings = 100
	for i := 0; i < postings; i++ {
		if err := service.Create(
			&models.Transaction{UserID: user.ID},
			balancedEntries(cash.ID, sales.ID, 0.01),
		); err != nil {
			t.Fatalf("create posting %d: %v", i, err)
		}
	}

	cashBalance, err := accountService.GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get cash balance: %v", err)
	}
	if cashBalance != 1 {
		t.Fatalf("expected 100 cents to sum to 1, got %v", cashBalance)
	}

	salesBalance, err := accountService.GetBalance(sales.ID)
	if err != nil {
		t.Fatalf("get sales balance: %v", err)
	}
	if salesBalance != 1 {
		t.Fatalf("expected revenue balance 1, got %v", salesBalance)
	}
}

func TestTransactionServiceRejectsOffByOneCent(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	sales := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	entries := []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 10.00},
		{AccountID: sales.ID, Type: models.Credit, Amount: 10.01},
	}

	if err := service.Create(&models.Transaction{UserID: user.ID}, entries); !errors.Is(err, services.ErrUnbalanced) {
		t.Fatalf("expected ErrUnbalanced, got %v", err)
	}
}

func TestLedgerCompoundReversalNetsToZero(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	sales := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)
	accountService := services.NewAccountService(db)

	transaction := &models.Transaction{UserID: user.ID, Description: "split sale"}
	entries := []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 30.33},
		{AccountID: cash.ID, Type: models.Debit, Amount: 19.67},
		{AccountID: sales.ID, Type: models.Credit, Amount: 50.00},
	}

	if err := service.Create(transaction, entries); err != nil {
		t.Fatalf("create compound transaction: %v", err)
	}

	cashBefore, err := accountService.GetBalance(cash.ID)
	if err != nil {
		t.Fatalf("get cash balance: %v", err)
	}
	if cashBefore != 50 {
		t.Fatalf("expected cash balance 50, got %v", cashBefore)
	}

	if _, _, err := service.Reverse(user.ID, transaction.ID); err != nil {
		t.Fatalf("reverse compound transaction: %v", err)
	}

	for _, account := range []models.Account{cash, sales} {
		balance, err := accountService.GetBalance(account.ID)
		if err != nil {
			t.Fatalf("get balance for %q: %v", account.Name, err)
		}
		if balance != 0 {
			t.Fatalf("expected %q balance 0 after reversal, got %v", account.Name, balance)
		}
	}
}

func TestFailedTransactionLeavesNoRows(t *testing.T) {
	db := testutil.NewDB(t)
	user := createUser(t, db, "owner@example.com")
	cash := createAccount(t, db, user.ID, "Cash", models.Asset)
	sales := createAccount(t, db, user.ID, "Sales", models.Revenue)
	service := services.NewTransactionService(db)

	entries := []models.Entry{
		{AccountID: cash.ID, Type: models.Debit, Amount: 10},
		{AccountID: sales.ID, Type: models.Credit, Amount: 9},
	}
	if err := service.Create(&models.Transaction{UserID: user.ID}, entries); !errors.Is(err, services.ErrUnbalanced) {
		t.Fatalf("expected ErrUnbalanced, got %v", err)
	}

	var transactions, storedEntries int64
	db.Model(&models.Transaction{}).Count(&transactions)
	db.Model(&models.Entry{}).Count(&storedEntries)
	if transactions != 0 || storedEntries != 0 {
		t.Fatalf("expected no rows after a rejected transaction, found %d transactions and %d entries", transactions, storedEntries)
	}
}
