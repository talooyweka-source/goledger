package models

import (
	"time"

	"gorm.io/gorm"
)

// Transaction represents a financial event that groups one or more entries.
type Transaction struct {
	ID          string    `json:"id" gorm:"type:uuid;primaryKey"`
	UserID      string    `json:"user_id" gorm:"type:uuid;not null;index"`
	Description string    `json:"description"`
	Date        time.Time `json:"date" gorm:"not null"`
	// ReversalOfID points at the transaction this one cancels, if any.
	// The unique index guarantees a transaction can only be reversed once.
	ReversalOfID *string   `json:"reversal_of_id,omitempty" gorm:"type:uuid;uniqueIndex"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// BeforeCreate assigns a UUID and defaults the date to now.
func (t *Transaction) BeforeCreate(tx *gorm.DB) error {
	if err := assignID(&t.ID); err != nil {
		return err
	}
	if t.Date.IsZero() {
		t.Date = time.Now()
	}
	return nil
}
