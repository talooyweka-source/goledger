package routes_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/talooyweka-source/goledger/internal/api/routes"
	"github.com/talooyweka-source/goledger/internal/testutil"
)

type accountBody struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Currency    string `json:"currency"`
	IsActive    bool   `json:"is_active"`
}

type trialBalanceRow struct {
	AccountID string  `json:"account_id"`
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Debit     float64 `json:"debit"`
	Credit    float64 `json:"credit"`
	Balance   float64 `json:"balance"`
}

type trialBalanceSection struct {
	Currency     string            `json:"currency"`
	Accounts     []trialBalanceRow `json:"accounts"`
	TotalDebits  float64           `json:"total_debits"`
	TotalCredits float64           `json:"total_credits"`
	Balanced     bool              `json:"balanced"`
}

type incomeLine struct {
	AccountID string  `json:"account_id"`
	Name      string  `json:"name"`
	Amount    float64 `json:"amount"`
}

type incomeSection struct {
	Currency      string       `json:"currency"`
	Revenue       []incomeLine `json:"revenue"`
	Expenses      []incomeLine `json:"expenses"`
	TotalRevenue  float64      `json:"total_revenue"`
	TotalExpenses float64      `json:"total_expenses"`
	NetIncome     float64      `json:"net_income"`
}

type entryBody struct {
	ID            string  `json:"id"`
	TransactionID string  `json:"transaction_id"`
	AccountID     string  `json:"account_id"`
	Type          string  `json:"type"`
	Amount        float64 `json:"amount"`
}

type transactionBody struct {
	ID           string      `json:"id"`
	UserID       string      `json:"user_id"`
	Description  string      `json:"description"`
	Date         time.Time   `json:"date"`
	ReversalOfID *string     `json:"reversal_of_id"`
	Entries      []entryBody `json:"entries"`
}

type transactionListBody struct {
	Transactions []transactionBody `json:"transactions"`
	Page         int               `json:"page"`
	PageSize     int               `json:"page_size"`
	Total        int64             `json:"total"`
	TotalPages   int               `json:"total_pages"`
}

type balanceBody struct {
	AccountID string  `json:"account_id"`
	Balance   float64 `json:"balance"`
	Currency  string  `json:"currency"`
}

// newRouter returns a router backed by an isolated test database.
func newRouter(t *testing.T) *gin.Engine {
	t.Helper()

	t.Setenv("JWT_SECRET", "test-secret")
	gin.SetMode(gin.TestMode)

	router, err := routes.SetupRouter(testutil.NewDB(t), nil)
	if err != nil {
		t.Fatalf("setup router: %v", err)
	}

	return router
}

// do issues an HTTP request against the router and returns the recorder.
func do(t *testing.T, router *gin.Engine, method, path, token string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()

	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		payload = bytes.NewReader(data)
	}

	req := httptest.NewRequest(method, path, payload)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// registerAndLogin creates a user and returns its JWT token.
func registerAndLogin(t *testing.T, router *gin.Engine, email string) string {
	t.Helper()

	rec := do(t, router, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name":     "Test User",
		"email":    email,
		"password": "secret123",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    email,
		"password": "secret123",
	})

	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &login); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if rec.Code != http.StatusOK || login.Token == "" {
		t.Fatalf("login: expected 200 with a token, got %d: %s", rec.Code, rec.Body.String())
	}

	return login.Token
}

// createAccount creates an account over HTTP and returns it.
func createAccount(t *testing.T, router *gin.Engine, token, name, accountType string) accountBody {
	t.Helper()

	rec := do(t, router, http.MethodPost, "/api/v1/accounts/", token, map[string]string{
		"name": name,
		"type": accountType,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create account: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var account accountBody
	if err := json.Unmarshal(rec.Body.Bytes(), &account); err != nil {
		t.Fatalf("decode account response: %v", err)
	}
	if account.ID == "" {
		t.Fatal("expected the created account to have an ID")
	}

	return account
}

func TestUpdateAccountEndpoint(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	account := createAccount(t, router, token, "Cash", "Asset")

	rec := do(t, router, http.MethodPut, "/api/v1/accounts/"+account.ID, token, map[string]interface{}{
		"name":        "Petty cash",
		"type":        "Asset",
		"description": "cash drawer",
		"currency":    "eur",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update account: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var updated accountBody
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if updated.Name != "Petty cash" || updated.Currency != "EUR" || updated.Description != "cash drawer" {
		t.Fatalf("unexpected updated account: %+v", updated)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/accounts/"+account.ID, token, nil)
	var stored accountBody
	if err := json.Unmarshal(rec.Body.Bytes(), &stored); err != nil {
		t.Fatalf("decode account: %v", err)
	}
	if stored.Name != "Petty cash" || stored.Currency != "EUR" {
		t.Fatalf("expected the update to persist, got %+v", stored)
	}
}

func TestUpdateAccountRejectsIntegrityViolations(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	sales := createAccount(t, router, token, "Sales", "Revenue")

	postTransaction(t, router, token, map[string]interface{}{
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 10},
			{"account_id": sales.ID, "type": "Credit", "amount": 10},
		},
	})

	tests := []struct {
		name string
		body map[string]interface{}
	}{
		{
			name: "type change with entries",
			body: map[string]interface{}{"name": "Cash", "type": "Expense"},
		},
		{
			name: "currency change with entries",
			body: map[string]interface{}{"name": "Cash", "type": "Asset", "currency": "EUR"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, router, http.MethodPut, "/api/v1/accounts/"+cash.ID, token, tt.body)
			if rec.Code != http.StatusConflict {
				t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}

	// A rename that keeps the type is allowed.
	rec := do(t, router, http.MethodPut, "/api/v1/accounts/"+cash.ID, token, map[string]interface{}{
		"name": "Cash on hand", "type": "Asset",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename account: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeleteAccountEndpoint(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	unused := createAccount(t, router, token, "Unused", "Expense")
	rec := do(t, router, http.MethodDelete, "/api/v1/accounts/"+unused.ID, token, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete account: expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodGet, "/api/v1/accounts/"+unused.ID, token, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected the deleted account to be gone, got %d: %s", rec.Code, rec.Body.String())
	}

	// Accounts carrying entries cannot be deleted.
	cash := createAccount(t, router, token, "Cash", "Asset")
	sales := createAccount(t, router, token, "Sales", "Revenue")
	postTransaction(t, router, token, map[string]interface{}{
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 5},
			{"account_id": sales.ID, "type": "Credit", "amount": 5},
		},
	})

	rec = do(t, router, http.MethodDelete, "/api/v1/accounts/"+cash.ID, token, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for an account with entries, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAccountUpdateAndDeleteAreScopedToTheOwner(t *testing.T) {
	router := newRouter(t)
	ownerToken := registerAndLogin(t, router, "owner@example.com")
	otherToken := registerAndLogin(t, router, "other@example.com")

	account := createAccount(t, router, ownerToken, "Cash", "Asset")

	rec := do(t, router, http.MethodPut, "/api/v1/accounts/"+account.ID, otherToken, map[string]interface{}{
		"name": "Hijacked", "type": "Asset",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for another user's account, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodDelete, "/api/v1/accounts/"+account.ID, otherToken, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for another user's account, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodPut, "/api/v1/accounts/does-not-exist", ownerToken, map[string]interface{}{
		"name": "Ghost", "type": "Asset",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for a missing account, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAccountValidationErrors(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	tests := []struct {
		name   string
		method string
		path   string
		body   map[string]interface{}
	}{
		{
			name:   "create with invalid type",
			method: http.MethodPost,
			path:   "/api/v1/accounts/",
			body:   map[string]interface{}{"name": "Bad", "type": "Nonsense"},
		},
		{
			name:   "create with invalid currency",
			method: http.MethodPost,
			path:   "/api/v1/accounts/",
			body:   map[string]interface{}{"name": "Bad", "type": "Asset", "currency": "EURO"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, router, tt.method, tt.path, token, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestReportEndpoints(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	sales := createAccount(t, router, token, "Sales", "Revenue")
	rent := createAccount(t, router, token, "Rent", "Expense")

	postTransaction(t, router, token, map[string]interface{}{
		"description": "January sale",
		"date":        "2026-01-15T12:00:00Z",
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 200},
			{"account_id": sales.ID, "type": "Credit", "amount": 200},
		},
	})
	postTransaction(t, router, token, map[string]interface{}{
		"description": "February rent",
		"date":        "2026-02-10T12:00:00Z",
		"entries": []map[string]interface{}{
			{"account_id": rent.ID, "type": "Debit", "amount": 50},
			{"account_id": cash.ID, "type": "Credit", "amount": 50},
		},
	})

	rec := do(t, router, http.MethodGet, "/api/v1/reports/trial-balance", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("trial balance: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var trial struct {
		Currencies []trialBalanceSection `json:"currencies"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &trial); err != nil {
		t.Fatalf("decode trial balance: %v", err)
	}
	if len(trial.Currencies) != 1 {
		t.Fatalf("expected one currency section, got %d", len(trial.Currencies))
	}

	section := trial.Currencies[0]
	if !section.Balanced || section.TotalDebits != 250 || section.TotalCredits != 250 {
		t.Fatalf("unexpected trial balance section: %+v", section)
	}

	balances := make(map[string]float64, len(section.Accounts))
	for _, row := range section.Accounts {
		balances[row.Name] = row.Balance
	}
	for name, want := range map[string]float64{"Cash": 150, "Sales": 200, "Rent": 50} {
		if balances[name] != want {
			t.Fatalf("expected %s balance %v, got %v", name, want, balances[name])
		}
	}

	rec = do(t, router, http.MethodGet, "/api/v1/reports/income-statement?start_date=2026-01-01&end_date=2026-02-28", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("income statement: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var income struct {
		Currencies []incomeSection `json:"currencies"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &income); err != nil {
		t.Fatalf("decode income statement: %v", err)
	}
	if len(income.Currencies) != 1 {
		t.Fatalf("expected one currency section, got %d", len(income.Currencies))
	}
	if got := income.Currencies[0]; got.TotalRevenue != 200 || got.TotalExpenses != 50 || got.NetIncome != 150 {
		t.Fatalf("unexpected income statement: %+v", got)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/reports/income-statement?start_date=2026-03-01&end_date=2026-03-31", token, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &income); err != nil {
		t.Fatalf("decode empty income statement: %v", err)
	}
	if len(income.Currencies) != 0 {
		t.Fatalf("expected no sections for an empty period, got %+v", income.Currencies)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/reports/trial-balance", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without a token, got %d", rec.Code)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/reports/income-statement?start_date=2026-03-01&end_date=2026-02-01", token, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an inverted range, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestFrontendIsServed(t *testing.T) {
	router := newRouter(t)

	rec := do(t, router, http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected the app shell, got %d", rec.Code)
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
		t.Fatalf("expected an HTML content type, got %q", contentType)
	}
	for _, marker := range []string{"GoLedger", "/static/app.js", "/static/styles.css"} {
		if !strings.Contains(rec.Body.String(), marker) {
			t.Fatalf("expected the app shell to reference %q", marker)
		}
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected security headers on the app shell")
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatal("expected a content security policy")
	}

	rec = do(t, router, http.MethodGet, "/static/app.js", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "GoLedger") {
		t.Fatalf("expected the frontend script, got %d", rec.Code)
	}

	rec = do(t, router, http.MethodGet, "/static/styles.css", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "--brand") {
		t.Fatalf("expected the frontend stylesheet, got %d", rec.Code)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/does-not-exist", "", nil)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Not found") {
		t.Fatalf("expected a JSON 404 for unknown API paths, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodGet, "/transactions", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "GoLedger") {
		t.Fatalf("expected the app shell for client-side routes, got %d", rec.Code)
	}
}

func TestDuplicateEmailRegistration(t *testing.T) {
	router := newRouter(t)
	registerAndLogin(t, router, "owner@example.com")

	rec := do(t, router, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name":     "Someone Else",
		"email":    "OWNER@example.com",
		"password": "secret123",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a duplicate email, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAccountListingIncludesInactive(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	account := createAccount(t, router, token, "Cash", "Asset")

	rec := do(t, router, http.MethodPut, "/api/v1/accounts/"+account.ID, token, map[string]interface{}{
		"name": "Cash", "type": "Asset", "is_active": false,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("deactivate account: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodGet, "/api/v1/accounts/", token, nil)
	var active []accountBody
	if err := json.Unmarshal(rec.Body.Bytes(), &active); err != nil {
		t.Fatalf("decode active accounts: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("expected no active accounts, got %+v", active)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/accounts/?include_inactive=true", token, nil)
	var all []accountBody
	if err := json.Unmarshal(rec.Body.Bytes(), &all); err != nil {
		t.Fatalf("decode all accounts: %v", err)
	}
	if len(all) != 1 || all[0].IsActive {
		t.Fatalf("expected one inactive account, got %+v", all)
	}
}

func TestTransactionEndpoints(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	revenue := createAccount(t, router, token, "Sales", "Revenue")

	rec := do(t, router, http.MethodPost, "/api/v1/transactions/", token, map[string]interface{}{
		"description": "Cash sale",
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 125.5},
			{"account_id": revenue.ID, "type": "Credit", "amount": 125.5},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("post transaction: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var posted transactionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &posted); err != nil {
		t.Fatalf("decode transaction response: %v", err)
	}
	if posted.ID == "" {
		t.Fatal("expected the transaction to have an ID")
	}
	if posted.Description != "Cash sale" || posted.Date.IsZero() {
		t.Fatalf("unexpected transaction: %+v", posted)
	}
	if len(posted.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(posted.Entries))
	}
	for _, entry := range posted.Entries {
		if entry.ID == "" || entry.TransactionID != posted.ID {
			t.Fatalf("unexpected entry: %+v", entry)
		}
	}

	// Listing returns the transaction with its entries.
	rec = do(t, router, http.MethodGet, "/api/v1/transactions/", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list transactions: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var list transactionListBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode transaction list: %v", err)
	}
	if list.Total != 1 || list.Page != 1 || list.PageSize != 20 || list.TotalPages != 1 {
		t.Fatalf("unexpected pagination metadata: %+v", list)
	}
	if len(list.Transactions) != 1 || list.Transactions[0].ID != posted.ID || len(list.Transactions[0].Entries) != 2 {
		t.Fatalf("unexpected transaction list: %+v", list.Transactions)
	}

	// Fetching a single transaction works.
	rec = do(t, router, http.MethodGet, "/api/v1/transactions/"+posted.ID, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get transaction: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// The posted entries move the asset balance.
	rec = do(t, router, http.MethodGet, "/api/v1/accounts/"+cash.ID+"/balance", token, nil)
	var balance balanceBody
	if err := json.Unmarshal(rec.Body.Bytes(), &balance); err != nil {
		t.Fatalf("decode balance response: %v", err)
	}
	if balance.Balance != 125.5 {
		t.Fatalf("expected cash balance 125.5, got %v", balance.Balance)
	}
}

func TestPostTransactionRejectsInvalidBodies(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	revenue := createAccount(t, router, token, "Sales", "Revenue")

	tests := []struct {
		name string
		body map[string]interface{}
	}{
		{
			name: "unbalanced",
			body: map[string]interface{}{"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Debit", "amount": 100},
				{"account_id": revenue.ID, "type": "Credit", "amount": 90},
			}},
		},
		{
			name: "single entry",
			body: map[string]interface{}{"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Debit", "amount": 100},
			}},
		},
		{
			name: "invalid entry type",
			body: map[string]interface{}{"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Nonsense", "amount": 100},
				{"account_id": revenue.ID, "type": "Credit", "amount": 100},
			}},
		},
		{
			name: "negative amount",
			body: map[string]interface{}{"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Debit", "amount": -100},
				{"account_id": revenue.ID, "type": "Credit", "amount": -100},
			}},
		},
		{
			name: "sub cent amount",
			body: map[string]interface{}{"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Debit", "amount": 10.001},
				{"account_id": revenue.ID, "type": "Credit", "amount": 10.001},
			}},
		},
		{
			name: "amount too large",
			body: map[string]interface{}{"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Debit", "amount": 1e14},
				{"account_id": revenue.ID, "type": "Credit", "amount": 1e14},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, router, http.MethodPost, "/api/v1/transactions/", token, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPostTransactionRejectsCurrencyMismatch(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")

	rec := do(t, router, http.MethodPost, "/api/v1/accounts/", token, map[string]string{
		"name": "Euro sales", "type": "Revenue", "currency": "EUR",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create euro account: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var euroSales accountBody
	if err := json.Unmarshal(rec.Body.Bytes(), &euroSales); err != nil {
		t.Fatalf("decode euro account: %v", err)
	}

	rec = do(t, router, http.MethodPost, "/api/v1/transactions/", token, map[string]interface{}{
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 10},
			{"account_id": euroSales.ID, "type": "Credit", "amount": 10},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for mixed currencies, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionsRequireAuthentication(t *testing.T) {
	router := newRouter(t)

	rec := do(t, router, http.MethodPost, "/api/v1/transactions/", "", map[string]interface{}{
		"entries": []map[string]interface{}{
			{"account_id": "any", "type": "Debit", "amount": 1},
			{"account_id": "any", "type": "Credit", "amount": 1},
		},
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionsAreScopedToTheOwner(t *testing.T) {
	router := newRouter(t)
	ownerToken := registerAndLogin(t, router, "owner@example.com")
	otherToken := registerAndLogin(t, router, "other@example.com")

	cash := createAccount(t, router, ownerToken, "Cash", "Asset")
	revenue := createAccount(t, router, ownerToken, "Sales", "Revenue")

	rec := do(t, router, http.MethodPost, "/api/v1/transactions/", ownerToken, map[string]interface{}{
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 10},
			{"account_id": revenue.ID, "type": "Credit", "amount": 10},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("post transaction: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var posted transactionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &posted); err != nil {
		t.Fatalf("decode transaction response: %v", err)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/transactions/"+posted.ID, otherToken, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for another user, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = do(t, router, http.MethodGet, "/api/v1/transactions/", otherToken, nil)
	var list transactionListBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode transaction list: %v", err)
	}
	if len(list.Transactions) != 0 || list.Total != 0 {
		t.Fatalf("expected no transactions for another user, got %+v", list)
	}
}

func TestReverseTransaction(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")
	otherToken := registerAndLogin(t, router, "other@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	sales := createAccount(t, router, token, "Sales", "Revenue")

	posted := postTransaction(t, router, token, map[string]interface{}{
		"description": "Cash sale",
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 100},
			{"account_id": sales.ID, "type": "Credit", "amount": 100},
		},
	})

	rec := do(t, router, http.MethodPost, "/api/v1/transactions/"+posted.ID+"/reverse", token, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("reverse transaction: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var reversal transactionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &reversal); err != nil {
		t.Fatalf("decode reversal response: %v", err)
	}
	if reversal.ID == "" || reversal.ReversalOfID == nil || *reversal.ReversalOfID != posted.ID {
		t.Fatalf("expected the reversal to reference the original, got %+v", reversal)
	}
	if len(reversal.Entries) != 2 {
		t.Fatalf("expected 2 mirrored entries, got %d", len(reversal.Entries))
	}
	for _, entry := range reversal.Entries {
		switch entry.AccountID {
		case cash.ID:
			if entry.Type != "Credit" {
				t.Fatalf("expected cash to be credited, got %+v", entry)
			}
		case sales.ID:
			if entry.Type != "Debit" {
				t.Fatalf("expected sales to be debited, got %+v", entry)
			}
		default:
			t.Fatalf("unexpected account in reversal: %+v", entry)
		}
	}

	// The reversal cancels the balance, and the original is still readable.
	rec = do(t, router, http.MethodGet, "/api/v1/accounts/"+cash.ID+"/balance", token, nil)
	var balance balanceBody
	if err := json.Unmarshal(rec.Body.Bytes(), &balance); err != nil {
		t.Fatalf("decode balance response: %v", err)
	}
	if balance.Balance != 0 {
		t.Fatalf("expected a zero balance after reversal, got %v", balance.Balance)
	}

	rec = do(t, router, http.MethodGet, "/api/v1/transactions/"+posted.ID, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected the original transaction to remain, got %d: %s", rec.Code, rec.Body.String())
	}

	// Reversing twice is a conflict.
	rec = do(t, router, http.MethodPost, "/api/v1/transactions/"+posted.ID+"/reverse", token, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a second reversal, got %d: %s", rec.Code, rec.Body.String())
	}

	// Another user cannot reverse the transaction.
	rec = do(t, router, http.MethodPost, "/api/v1/transactions/"+posted.ID+"/reverse", otherToken, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for another user, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionListPaginationAndFilters(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	sales := createAccount(t, router, token, "Sales", "Revenue")

	for _, date := range []string{
		"2026-01-05T10:00:00Z",
		"2026-02-10T10:00:00Z",
		"2026-03-15T10:00:00Z",
	} {
		postTransaction(t, router, token, map[string]interface{}{
			"description": "sale on " + date,
			"date":        date,
			"entries": []map[string]interface{}{
				{"account_id": cash.ID, "type": "Debit", "amount": 10},
				{"account_id": sales.ID, "type": "Credit", "amount": 10},
			},
		})
	}

	firstPage := listTransactions(t, router, token, "/api/v1/transactions/?page=1&page_size=2")
	if firstPage.Page != 1 || firstPage.PageSize != 2 || firstPage.Total != 3 || firstPage.TotalPages != 2 {
		t.Fatalf("unexpected pagination metadata: %+v", firstPage)
	}
	if len(firstPage.Transactions) != 2 {
		t.Fatalf("expected 2 transactions on the first page, got %d", len(firstPage.Transactions))
	}

	secondPage := listTransactions(t, router, token, "/api/v1/transactions/?page=2&page_size=2")
	if len(secondPage.Transactions) != 1 || secondPage.Total != 3 {
		t.Fatalf("unexpected second page: %+v", secondPage)
	}

	february := listTransactions(t, router, token, "/api/v1/transactions/?start_date=2026-02-01&end_date=2026-02-28")
	if february.Total != 1 || len(february.Transactions) != 1 {
		t.Fatalf("expected only the February transaction, got %+v", february)
	}

	sinceFebruary := listTransactions(t, router, token, "/api/v1/transactions/?start_date=2026-02-01")
	if sinceFebruary.Total != 2 {
		t.Fatalf("expected 2 transactions from February on, got %+v", sinceFebruary)
	}

	untilFebruary := listTransactions(t, router, token, "/api/v1/transactions/?end_date=2026-02-28")
	if untilFebruary.Total != 2 {
		t.Fatalf("expected 2 transactions up to February, got %+v", untilFebruary)
	}
}

func TestTransactionListRejectsInvalidQueryParameters(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	queries := []string{
		"page=0",
		"page=abc",
		"page_size=0",
		"page_size=101",
		"start_date=bogus",
		"end_date=2026-13-01",
		"start_date=2026-03-01&end_date=2026-02-01",
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			rec := do(t, router, http.MethodGet, "/api/v1/transactions/?"+query, token, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// postTransaction posts a transaction over HTTP and returns it.
func postTransaction(t *testing.T, router *gin.Engine, token string, body map[string]interface{}) transactionBody {
	t.Helper()

	rec := do(t, router, http.MethodPost, "/api/v1/transactions/", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("post transaction: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var posted transactionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &posted); err != nil {
		t.Fatalf("decode transaction response: %v", err)
	}
	return posted
}

// listTransactions fetches a transaction list page and decodes it.
func listTransactions(t *testing.T, router *gin.Engine, token, path string) transactionListBody {
	t.Helper()

	rec := do(t, router, http.MethodGet, path, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list transactions: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var list transactionListBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode transaction list: %v", err)
	}
	return list
}

func TestConcurrentReversalRequestsOnlyOneSucceeds(t *testing.T) {
	router := newRouter(t)
	token := registerAndLogin(t, router, "owner@example.com")

	cash := createAccount(t, router, token, "Cash", "Asset")
	sales := createAccount(t, router, token, "Sales", "Revenue")

	posted := postTransaction(t, router, token, map[string]interface{}{
		"entries": []map[string]interface{}{
			{"account_id": cash.ID, "type": "Debit", "amount": 40},
			{"account_id": sales.ID, "type": "Credit", "amount": 40},
		},
	})

	const attempts = 6
	statuses := make([]int, attempts)

	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			rec := do(t, router, http.MethodPost, "/api/v1/transactions/"+posted.ID+"/reverse", token, nil)
			statuses[index] = rec.Code
		}(i)
	}
	wg.Wait()

	created, conflicted := 0, 0
	for _, status := range statuses {
		switch status {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicted++
		default:
			t.Fatalf("unexpected status from a concurrent reversal: %d", status)
		}
	}
	if created != 1 || conflicted != attempts-1 {
		t.Fatalf("expected one 201 and %d conflicts, got %d and %d", attempts-1, created, conflicted)
	}

	rec := do(t, router, http.MethodGet, "/api/v1/accounts/"+cash.ID+"/balance", token, nil)
	var balance balanceBody
	if err := json.Unmarshal(rec.Body.Bytes(), &balance); err != nil {
		t.Fatalf("decode balance response: %v", err)
	}
	if balance.Balance != 0 {
		t.Fatalf("expected a zero balance after the concurrent reversals, got %v", balance.Balance)
	}
}

// TestHealthEndpoint pins the liveness probe the deployment scripts and the
// README advertise. It also catches the failure mode where the binary on :8080
// is an entrypoint other than cmd/server, which serves no /health route at all.
func TestHealthEndpoint(t *testing.T) {
	router := newRouter(t)

	rec := do(t, router, http.MethodGet, "/health", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body.Status != "ok" || body.Version == "" {
		t.Fatalf("unexpected health payload: %+v", body)
	}
}
func TestSetupRouterAcceptsValidTrustedProxies(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	gin.SetMode(gin.TestMode)

	trustedProxies := []string{
		"127.0.0.1",
		"10.0.0.0/8",
	}

	_, err := routes.SetupRouter(testutil.NewDB(t), trustedProxies)
	if err != nil {
		t.Fatalf("expected valid trusted proxies to be accepted, got: %v", err)
	}
}

func TestSetupRouterRejectsInvalidTrustedProxy(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	gin.SetMode(gin.TestMode)

	trustedProxies := []string{
		"not-an-ip-address",
	}

	_, err := routes.SetupRouter(testutil.NewDB(t), trustedProxies)
	if err == nil {
		t.Fatal("expected invalid trusted proxy configuration to return an error")
	}
}
func TestRegisterRateLimitCannotBeBypassedWithForwardedIP(t *testing.T) {
	router := newRouter(t)

	for i := 1; i <= 6; i++ {
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/auth/register",
			strings.NewReader("{}"),
		)

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113."+strconv.Itoa(i))

		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		if i <= 5 && recorder.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d was unexpectedly rate limited", i)
		}

		if i == 6 {
			if recorder.Code != http.StatusTooManyRequests {
				t.Fatalf("expected request 6 to receive HTTP 429, got %d", recorder.Code)
			}

			if recorder.Header().Get("Retry-After") == "" {
				t.Fatal("expected Retry-After header on rate-limited request")
			}
		}
	}
}
func TestRegisterAndLoginRateLimitsAreIndependent(t *testing.T) {
	router := newRouter(t)

	// Exhaust the registration limit.
	for i := 1; i <= 6; i++ {
		rec := do(t, router, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
			"name":     "Test User",
			"email":    "user" + strconv.Itoa(i) + "@example.com",
			"password": "secret123",
		})

		if i <= 5 && rec.Code == http.StatusTooManyRequests {
			t.Fatalf("registration request %d was unexpectedly rate limited", i)
		}

		if i == 6 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected registration request 6 to receive HTTP 429, got %d", rec.Code)
		}
	}

	// Login should still have its own independent allowance.
	login := do(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    "missing@example.com",
		"password": "wrong-password",
	})

	if login.Code != http.StatusUnauthorized {
		t.Fatalf("expected login to reach authentication and return HTTP 401, got %d: %s",
			login.Code, login.Body.String())
	}
}
