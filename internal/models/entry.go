package models

import (
	"time"

	"gorm.io/gorm"
)

// EntryType represents the side of an accounting entry.
type EntryType string

const (
	Debit  EntryType = "Debit"
	Credit EntryType = "Credit"
)

// IsValidEntryType checks whether an entry type is supported.
func IsValidEntryType(entryType string) bool {
	switch EntryType(entryType) {
	case Debit, Credit:
		return true
	default:
		return false
	}
}

// Entry is one leg of a transaction, posted against a single account.
type Entry struct {
	ID            string    `json:"id" gorm:"type:uuid;primaryKey"`
	TransactionID string    `json:"transaction_id" gorm:"type:uuid;not null;index"`
	AccountID     string    `json:"account_id" gorm:"type:uuid;not null;index"`
	Type          EntryType `json:"type" gorm:"not null"`
	Amount        float64   `json:"amount" gorm:"not null"`
	CreatedAt     time.Time `json:"created_at"`
}

// BeforeCreate assigns a UUID when the caller did not provide one.
func (e *Entry) BeforeCreate(tx *gorm.DB) error {
	return assignID(&e.ID)
}
