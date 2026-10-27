package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// TransactionHandler handles all transaction-related HTTP endpoints.
type TransactionHandler struct {
	transactionService TransactionService
}

// NewTransactionHandler creates a new TransactionHandler.
func NewTransactionHandler(transactionService TransactionService) *TransactionHandler {
	return &TransactionHandler{transactionService: transactionService}
}

// CreateEntryRequest defines one leg of a transaction in a request body.
type CreateEntryRequest struct {
	AccountID string  `json:"account_id" binding:"required"`
	Type      string  `json:"type" binding:"required"`
	Amount    float64 `json:"amount" binding:"required,gt=0"`
}

// CreateTransactionRequest defines the expected request body for posting a transaction.
type CreateTransactionRequest struct {
	Description string               `json:"description"`
	Date        *time.Time           `json:"date"`
	Entries     []CreateEntryRequest `json:"entries" binding:"required,min=2,dive"`
}

// transactionResponse is a transaction together with its entries.
type transactionResponse struct {
	models.Transaction
	Entries []models.Entry `json:"entries"`
}

// transactionListResponse is one page of transactions plus pagination metadata.
type transactionListResponse struct {
	Transactions []transactionResponse `json:"transactions"`
	Page         int                   `json:"page"`
	PageSize     int                   `json:"page_size"`
	Total        int64                 `json:"total"`
	TotalPages   int                   `json:"total_pages"`
}

// Create posts a balanced double-entry transaction for the authenticated user.
// POST /api/v1/transactions
func (h *TransactionHandler) Create(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	var req CreateTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	transaction := &models.Transaction{
		UserID:      userID.(string),
		Description: req.Description,
	}
	if req.Date != nil {
		transaction.Date = *req.Date
	}

	entries := make([]models.Entry, len(req.Entries))
	for i, e := range req.Entries {
		entries[i] = models.Entry{
			AccountID: e.AccountID,
			Type:      models.EntryType(e.Type),
			Amount:    e.Amount,
		}
	}

	if err := h.transactionService.Create(transaction, entries); err != nil {
		writeTransactionError(c, err)
		return
	}

	c.JSON(http.StatusCreated, transactionResponse{
		Transaction: *transaction,
		Entries:     entries,
	})
}

// GetUserTransactions returns one page of the authenticated user's transactions.
// GET /api/v1/transactions?page=1&page_size=20&start_date=2026-01-01&end_date=2026-01-31
//
// start_date is inclusive and end_date is inclusive of the whole day when given
// as YYYY-MM-DD; both also accept RFC3339 timestamps.
func (h *TransactionHandler) GetUserTransactions(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	filter := services.TransactionFilter{
		UserID:   userID.(string),
		Page:     1,
		PageSize: defaultPageSize,
	}

	if raw := c.Query("page"); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil || page < 1 {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "page must be a positive integer",
			})
			return
		}
		filter.Page = page
	}

	if raw := c.Query("page_size"); raw != "" {
		size, err := strconv.Atoi(raw)
		if err != nil || size < 1 || size > maxPageSize {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": fmt.Sprintf("page_size must be between 1 and %d", maxPageSize),
			})
			return
		}
		filter.PageSize = size
	}

	if raw := c.Query("start_date"); raw != "" {
		start, _, err := parseFilterDate(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start_date: " + err.Error()})
			return
		}
		filter.StartDate = &start
	}

	if raw := c.Query("end_date"); raw != "" {
		end, dateOnly, err := parseFilterDate(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid end_date: " + err.Error()})
			return
		}
		if dateOnly {
			// The filter upper bound is exclusive, so include the whole given day.
			end = end.AddDate(0, 0, 1)
		}
		filter.EndDate = &end
	}

	if filter.StartDate != nil && filter.EndDate != nil && !filter.StartDate.Before(*filter.EndDate) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "start_date must be before end_date",
		})
		return
	}

	transactions, entries, total, err := h.transactionService.List(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch transactions",
		})
		return
	}

	response := transactionListResponse{
		Transactions: make([]transactionResponse, len(transactions)),
		Page:         filter.Page,
		PageSize:     filter.PageSize,
		Total:        total,
		TotalPages:   int((total + int64(filter.PageSize) - 1) / int64(filter.PageSize)),
	}
	for i, transaction := range transactions {
		response.Transactions[i] = transactionResponse{
			Transaction: transaction,
			Entries:     entries[transaction.ID],
		}
	}

	c.JSON(http.StatusOK, response)
}

// parseFilterDate accepts a YYYY-MM-DD date or an RFC3339 timestamp and reports
// whether the value was a date without a time.
func parseFilterDate(value string) (time.Time, bool, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, false, nil
	}

	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return time.Time{}, false, errors.New("expected YYYY-MM-DD or an RFC3339 timestamp")
	}
	return parsed, true, nil
}

// GetTransaction returns a single transaction owned by the authenticated user.
// GET /api/v1/transactions/:id
func (h *TransactionHandler) GetTransaction(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	transactionID := c.Param("id")
	if transactionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Transaction ID is required",
		})
		return
	}

	transaction, entries, err := h.transactionService.GetByID(userID.(string), transactionID)
	if err != nil {
		writeTransactionError(c, err)
		return
	}

	c.JSON(http.StatusOK, transactionResponse{
		Transaction: *transaction,
		Entries:     entries,
	})
}

// Reverse voids a transaction by posting its mirror-image transaction.
// POST /api/v1/transactions/:id/reverse
func (h *TransactionHandler) Reverse(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	transactionID := c.Param("id")
	if transactionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Transaction ID is required",
		})
		return
	}

	reversal, entries, err := h.transactionService.Reverse(userID.(string), transactionID)
	if err != nil {
		writeTransactionError(c, err)
		return
	}

	c.JSON(http.StatusCreated, transactionResponse{
		Transaction: *reversal,
		Entries:     entries,
	})
}

// writeTransactionError maps service errors to HTTP responses.
func writeTransactionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrTransactionNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"error": err.Error(),
		})
	case errors.Is(err, services.ErrAlreadyReversed):
		c.JSON(http.StatusConflict, gin.H{
			"error": err.Error(),
		})
	case errors.Is(err, services.ErrAccountNotFound),
		errors.Is(err, services.ErrTooFewEntries),
		errors.Is(err, services.ErrTooManyEntries),
		errors.Is(err, services.ErrMissingAccount),
		errors.Is(err, services.ErrInvalidEntryType),
		errors.Is(err, services.ErrInvalidAmount),
		errors.Is(err, services.ErrSubCentAmount),
		errors.Is(err, services.ErrAmountTooLarge),
		errors.Is(err, services.ErrCurrencyMismatch),
		errors.Is(err, services.ErrUnbalanced):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to process transaction",
		})
	}
}
