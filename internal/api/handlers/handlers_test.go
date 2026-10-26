package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/talooyweka-source/goledger/internal/api/handlers"
	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
)

const testUserID = "user-1"

// errUnexpectedCall guards against a handler calling a service method the test
// did not stub.
var errUnexpectedCall = errors.New("unexpected service call")

type stubAccountService struct {
	create      func(*models.Account) error
	getByUserID func(string, bool) ([]models.Account, error)
	getByID     func(string) (*models.Account, error)
	update      func(string, *models.Account) error
	delete      func(string, string) error
	getBalance  func(string) (float64, error)
}

func (s *stubAccountService) Create(account *models.Account) error {
	if s.create == nil {
		return errUnexpectedCall
	}
	return s.create(account)
}

func (s *stubAccountService) GetByUserID(userID string, includeInactive bool) ([]models.Account, error) {
	if s.getByUserID == nil {
		return nil, errUnexpectedCall
	}
	return s.getByUserID(userID, includeInactive)
}

func (s *stubAccountService) GetByID(id string) (*models.Account, error) {
	if s.getByID == nil {
		return nil, errUnexpectedCall
	}
	return s.getByID(id)
}

func (s *stubAccountService) Update(userID string, account *models.Account) error {
	if s.update == nil {
		return errUnexpectedCall
	}
	return s.update(userID, account)
}

func (s *stubAccountService) Delete(userID, accountID string) error {
	if s.delete == nil {
		return errUnexpectedCall
	}
	return s.delete(userID, accountID)
}

func (s *stubAccountService) GetBalance(accountID string) (float64, error) {
	if s.getBalance == nil {
		return 0, errUnexpectedCall
	}
	return s.getBalance(accountID)
}

type stubTransactionService struct {
	create  func(*models.Transaction, []models.Entry) error
	getByID func(string, string) (*models.Transaction, []models.Entry, error)
	list    func(services.TransactionFilter) ([]models.Transaction, map[string][]models.Entry, int64, error)
	reverse func(string, string) (*models.Transaction, []models.Entry, error)
}

func (s *stubTransactionService) Create(transaction *models.Transaction, entries []models.Entry) error {
	if s.create == nil {
		return errUnexpectedCall
	}
	return s.create(transaction, entries)
}

func (s *stubTransactionService) GetByID(userID, id string) (*models.Transaction, []models.Entry, error) {
	if s.getByID == nil {
		return nil, nil, errUnexpectedCall
	}
	return s.getByID(userID, id)
}

func (s *stubTransactionService) List(filter services.TransactionFilter) ([]models.Transaction, map[string][]models.Entry, int64, error) {
	if s.list == nil {
		return nil, nil, 0, errUnexpectedCall
	}
	return s.list(filter)
}

func (s *stubTransactionService) Reverse(userID, transactionID string) (*models.Transaction, []models.Entry, error) {
	if s.reverse == nil {
		return nil, nil, errUnexpectedCall
	}
	return s.reverse(userID, transactionID)
}

type stubReportService struct {
	trial  func(string) ([]services.TrialBalanceSection, error)
	income func(string, *time.Time, *time.Time) ([]services.IncomeStatementSection, error)
}

func (s *stubReportService) TrialBalance(userID string) ([]services.TrialBalanceSection, error) {
	if s.trial == nil {
		return nil, errUnexpectedCall
	}
	return s.trial(userID)
}

func (s *stubReportService) IncomeStatement(userID string, start, end *time.Time) ([]services.IncomeStatementSection, error) {
	if s.income == nil {
		return nil, errUnexpectedCall
	}
	return s.income(userID, start, end)
}

// newTestRouter builds a router that optionally injects an authenticated user.
func newTestRouter(userID string, register func(*gin.Engine)) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(func(c *gin.Context) {
		if userID != "" {
			c.Set("user_id", userID)
		}
	})
	register(router)

	return router
}

func performRequest(router *gin.Engine, method, path string, body interface{}) *httptest.ResponseRecorder {
	var payload *bytes.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		payload = bytes.NewReader(data)
	} else {
		payload = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, payload)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAccountHandlerCreateErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "invalid type", err: services.ErrInvalidAccountType, wantStatus: http.StatusBadRequest},
		{name: "invalid currency", err: services.ErrInvalidCurrency, wantStatus: http.StatusBadRequest},
		{name: "unexpected failure", err: errors.New("database exploded"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &stubAccountService{create: func(*models.Account) error { return tt.err }}
			handler := handlers.NewAccountHandler(service)

			router := newTestRouter(testUserID, func(r *gin.Engine) {
				r.POST("/accounts/", handler.Create)
			})

			rec := performRequest(router, http.MethodPost, "/accounts/", map[string]string{
				"name": "Cash", "type": "Asset",
			})
			if rec.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAccountHandlerRequiresAuthentication(t *testing.T) {
	handler := handlers.NewAccountHandler(&stubAccountService{})

	router := newTestRouter("", func(r *gin.Engine) {
		r.GET("/accounts/", handler.GetUserAccounts)
	})

	rec := performRequest(router, http.MethodGet, "/accounts/", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAccountHandlerUpdateRejectsOtherOwners(t *testing.T) {
	updateCalled := false

	service := &stubAccountService{
		getByID: func(string) (*models.Account, error) {
			return &models.Account{ID: "account-1", UserID: "someone-else", Type: models.Asset}, nil
		},
		update: func(string, *models.Account) error {
			updateCalled = true
			return nil
		},
	}
	handler := handlers.NewAccountHandler(service)

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.PUT("/accounts/:id", handler.Update)
	})

	rec := performRequest(router, http.MethodPut, "/accounts/account-1", map[string]string{
		"name": "Hijacked", "type": "Asset",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if updateCalled {
		t.Fatal("expected the handler not to call Update for another user's account")
	}
}

func TestAccountHandlerUpdateMapsIntegrityErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "type locked", err: services.ErrAccountTypeLocked, wantStatus: http.StatusConflict},
		{name: "currency locked", err: services.ErrAccountCurrencyLocked, wantStatus: http.StatusConflict},
		{name: "not found", err: services.ErrAccountNotFound, wantStatus: http.StatusNotFound},
		{name: "unexpected", err: errors.New("disk on fire"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &stubAccountService{
				getByID: func(string) (*models.Account, error) {
					return &models.Account{ID: "account-1", UserID: testUserID, Type: models.Asset, Currency: "USD"}, nil
				},
				update: func(string, *models.Account) error { return tt.err },
			}
			handler := handlers.NewAccountHandler(service)

			router := newTestRouter(testUserID, func(r *gin.Engine) {
				r.PUT("/accounts/:id", handler.Update)
			})

			rec := performRequest(router, http.MethodPut, "/accounts/account-1", map[string]string{
				"name": "Cash", "type": "Asset",
			})
			if rec.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAccountHandlerDeleteMapsEntriesConflict(t *testing.T) {
	service := &stubAccountService{
		delete: func(string, string) error { return services.ErrAccountHasEntries },
	}
	handler := handlers.NewAccountHandler(service)

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.DELETE("/accounts/:id", handler.Delete)
	})

	rec := performRequest(router, http.MethodDelete, "/accounts/account-1", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionHandlerCreateErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "unbalanced", err: services.ErrUnbalanced, wantStatus: http.StatusBadRequest},
		{name: "sub cent", err: services.ErrSubCentAmount, wantStatus: http.StatusBadRequest},
		{name: "currency mismatch", err: services.ErrCurrencyMismatch, wantStatus: http.StatusBadRequest},
		{name: "unexpected", err: errors.New("database exploded"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &stubTransactionService{
				create: func(*models.Transaction, []models.Entry) error { return tt.err },
			}
			handler := handlers.NewTransactionHandler(service)

			router := newTestRouter(testUserID, func(r *gin.Engine) {
				r.POST("/transactions/", handler.Create)
			})

			rec := performRequest(router, http.MethodPost, "/transactions/", map[string]interface{}{
				"entries": []map[string]interface{}{
					{"account_id": "a", "type": "Debit", "amount": 10},
					{"account_id": "b", "type": "Credit", "amount": 10},
				},
			})
			if rec.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestTransactionHandlerReverseConflict(t *testing.T) {
	service := &stubTransactionService{
		reverse: func(string, string) (*models.Transaction, []models.Entry, error) {
			return nil, nil, services.ErrAlreadyReversed
		},
	}
	handler := handlers.NewTransactionHandler(service)

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.POST("/transactions/:id/reverse", handler.Reverse)
	})

	rec := performRequest(router, http.MethodPost, "/transactions/transaction-1/reverse", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReportHandlerTrialBalanceError(t *testing.T) {
	service := &stubReportService{
		trial: func(string) ([]services.TrialBalanceSection, error) {
			return nil, errors.New("database exploded")
		},
	}
	handler := handlers.NewReportHandler(service)

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.GET("/reports/trial-balance", handler.TrialBalance)
	})

	rec := performRequest(router, http.MethodGet, "/reports/trial-balance", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReportHandlerRequiresAuthentication(t *testing.T) {
	handler := handlers.NewReportHandler(&stubReportService{})

	router := newTestRouter("", func(r *gin.Engine) {
		r.GET("/reports/trial-balance", handler.TrialBalance)
	})

	rec := performRequest(router, http.MethodGet, "/reports/trial-balance", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReportHandlerIncomeStatementRejectsInvertedRange(t *testing.T) {
	handler := handlers.NewReportHandler(&stubReportService{})

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.GET("/reports/income-statement", handler.IncomeStatement)
	})

	rec := performRequest(router, http.MethodGet, "/reports/income-statement?start_date=2026-03-01&end_date=2026-02-01", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReportHandlerIncomeStatementError(t *testing.T) {
	service := &stubReportService{
		income: func(string, *time.Time, *time.Time) ([]services.IncomeStatementSection, error) {
			return nil, errors.New("database exploded")
		},
	}
	handler := handlers.NewReportHandler(service)

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.GET("/reports/income-statement", handler.IncomeStatement)
	})

	rec := performRequest(router, http.MethodGet, "/reports/income-statement", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTransactionHandlerListUnexpectedError(t *testing.T) {
	service := &stubTransactionService{
		list: func(services.TransactionFilter) ([]models.Transaction, map[string][]models.Entry, int64, error) {
			return nil, nil, 0, errors.New("database exploded")
		},
	}
	handler := handlers.NewTransactionHandler(service)

	router := newTestRouter(testUserID, func(r *gin.Engine) {
		r.GET("/transactions/", handler.GetUserTransactions)
	})

	rec := performRequest(router, http.MethodGet, "/transactions/", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
}
