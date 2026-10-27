package models

import "gorm.io/gorm"

// AccountType represents one of the five main accounting categories.
type AccountType string

const (
	Asset     AccountType = "Asset"
	Liability AccountType = "Liability"
	Equity    AccountType = "Equity"
	Revenue   AccountType = "Revenue"
	Expense   AccountType = "Expense"
)

// IsValidAccountType checks whether an account type is supported.
func IsValidAccountType(accountType string) bool {
	switch AccountType(accountType) {
	case Asset, Liability, Equity, Revenue, Expense:
		return true
	default:
		return false
	}
}

// Account represents a financial account belonging to a user.
type Account struct {
	ID          string         `json:"id" gorm:"type:uuid;primaryKey"`
	UserID      string         `json:"user_id" gorm:"type:uuid;not null;index"`
	Name        string         `json:"name" gorm:"not null"`
	Type        AccountType    `json:"type" gorm:"not null"`
	Description string         `json:"description"`
	Currency    string         `json:"currency" gorm:"not null;default:USD"`
	IsActive    bool           `json:"is_active" gorm:"not null;default:true"`
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`
}

// BeforeCreate assigns a UUID when the caller did not provide one.
func (a *Account) BeforeCreate(tx *gorm.DB) error {
	return assignID(&a.ID)
}
