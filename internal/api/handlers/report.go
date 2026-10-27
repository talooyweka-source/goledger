package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/talooyweka-source/goledger/internal/services"
)

// ReportHandler handles the financial statement endpoints.
type ReportHandler struct {
	reportService ReportService
}

// NewReportHandler creates a new ReportHandler.
func NewReportHandler(reportService ReportService) *ReportHandler {
	return &ReportHandler{reportService: reportService}
}

// TrialBalance returns debit and credit totals per account, grouped by currency.
// GET /api/v1/reports/trial-balance
func (h *ReportHandler) TrialBalance(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	sections, err := h.reportService.TrialBalance(userID.(string))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to build trial balance",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"currencies": sections,
	})
}

// IncomeStatement returns revenue and expenses for a date range, grouped by currency.
// GET /api/v1/reports/income-statement?start_date=2026-01-01&end_date=2026-12-31
func (h *ReportHandler) IncomeStatement(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	start, end, err := parseReportRange(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	sections, err := h.reportService.IncomeStatement(userID.(string), start, end)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to build income statement",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"start_date": start,
		"end_date":   end,
		"currencies": sections,
	})
}

// parseReportRange reads start_date and end_date query parameters.
// Dates without a time include the whole day; EndDate is exclusive.
func parseReportRange(c *gin.Context) (*time.Time, *time.Time, error) {
	var start, end *time.Time

	if raw := c.Query("start_date"); raw != "" {
		parsed, _, err := parseFilterDate(raw)
		if err != nil {
			return nil, nil, err
		}
		start = &parsed
	}

	if raw := c.Query("end_date"); raw != "" {
		parsed, dateOnly, err := parseFilterDate(raw)
		if err != nil {
			return nil, nil, err
		}
		if dateOnly {
			parsed = parsed.AddDate(0, 0, 1)
		}
		end = &parsed
	}

	if start != nil && end != nil && !start.Before(*end) {
		return nil, nil, services.ErrInvalidDateRange
	}

	return start, end, nil
}
