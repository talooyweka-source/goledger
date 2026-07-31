package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/internal/services"
)

// AccountHandler handles all account-related HTTP endpoints
type AccountHandler struct {
	accountService *services.AccountService
}

// NewAccountHandler creates a new AccountHandler
func NewAccountHandler(accountService *services.AccountService) *AccountHandler {
	return &AccountHandler{accountService: accountService}
}

// CreateAccountRequest defines the expected request body for creating an account
type CreateAccountRequest struct {
	Name        string `json:"name" binding:"required"`
	Type        string `json:"type" binding:"required"`
	Description string `json:"description"`
	Currency    string `json:"currency"`
}

// Create creates a new account for the authenticated user
// POST /api/v1/accounts
func (h *AccountHandler) Create(c *gin.Context) {
	// Get user ID from context (set by auth middleware)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	// Bind and validate the request
	var req CreateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// Create the account model
	account := &models.Account{
		UserID:      userID.(string), // Type assertion: convert interface{} to string
		Name:        req.Name,
		Type:        models.AccountType(req.Type),
		Description: req.Description,
		Currency:    req.Currency,
	}

	// Call the service to create the account
	if err := h.accountService.Create(account); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Return the created account
	c.JSON(http.StatusCreated, account)
}

// GetUserAccounts returns all accounts for the authenticated user
// GET /api/v1/accounts
func (h *AccountHandler) GetUserAccounts(c *gin.Context) {
	// Get user ID from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	// Call the service to get the user's accounts
	accounts, err := h.accountService.GetByUserID(userID.(string))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch accounts",
		})
		return
	}

	c.JSON(http.StatusOK, accounts)
}

// GetAccount returns a specific account by ID
// GET /api/v1/accounts/:id
func (h *AccountHandler) GetAccount(c *gin.Context) {
	// Get account ID from URL parameter
	accountID := c.Param("id")
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Account ID is required",
		})
		return
	}

	// Call the service to get the account
	account, err := h.accountService.GetByID(accountID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Security: Check if the account belongs to the authenticated user
	userID, _ := c.Get("user_id")
	if account.UserID != userID.(string) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "You don't have access to this account",
		})
		return
	}

	c.JSON(http.StatusOK, account)
}

// GetAccountBalance returns the current balance of an account
// GET /api/v1/accounts/:id/balance
func (h *AccountHandler) GetAccountBalance(c *gin.Context) {
	// Get account ID from URL parameter
	accountID := c.Param("id")
	if accountID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Account ID is required",
		})
		return
	}

	// First, check if the account exists and belongs to the user
	account, err := h.accountService.GetByID(accountID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Security: Check ownership
	userID, _ := c.Get("user_id")
	if account.UserID != userID.(string) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "You don't have access to this account",
		})
		return
	}

	// Calculate the balance
	balance, err := h.accountService.GetBalance(accountID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"account_id": accountID,
		"balance":    balance,
		"currency":   account.Currency,
	})
}
