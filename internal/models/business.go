package models

import (
	"errors"
	"gorm.io/gorm"
	"strings"
)

// Business represents an organisation whose financial records
// are maintained in GoLedger.
type Business struct {
	ID                      string               `json:"id" gorm:"type:uuid;primaryKey"`
	Name                    string               `json:"name" gorm:"not null"`
	LegalName               string               `json:"legal_name"`
	Country                 string               `json:"country" gorm:"not null"`
	BaseCurrency            string               `json:"base_currency" gorm:"not null"`
	FinancialYearStartMonth int                  `json:"financial_year_start_month" gorm:"not null;default:1"`
	BusinessEmail           string               `json:"business_email"`
	BusinessPhone           string               `json:"business_phone"`
	Address                 string               `json:"address"`
	Memberships             []BusinessMembership `json:"-" gorm:"foreignKey:BusinessID;references:ID"`
}

// BeforeSave applies defaults and validates the business before saving.
func (b *Business) BeforeSave(tx *gorm.DB) error {
	b.Name = strings.TrimSpace(b.Name)
	b.Country = strings.TrimSpace(b.Country)
	b.BaseCurrency = strings.ToUpper(strings.TrimSpace(b.BaseCurrency))

	if b.Name == "" {
		return errors.New("business name is required")
	}

	if b.Country == "" {
		return errors.New("business country is required")
	}

	if len(b.BaseCurrency) != 3 {
		return errors.New("base currency must be a three-letter code")
	}

	for _, char := range b.BaseCurrency {
		if char < 'A' || char > 'Z' {
			return errors.New("base currency must contain only letters")
		}
	}

	// A zero value means the caller did not specify a month.
	if b.FinancialYearStartMonth == 0 {
		b.FinancialYearStartMonth = 1
	}

	if b.FinancialYearStartMonth < 1 || b.FinancialYearStartMonth > 12 {
		return errors.New("financial year start month must be between 1 and 12")
	}

	return nil
}

// BeforeCreate assigns a UUID when the caller did not provide one.
func (b *Business) BeforeCreate(tx *gorm.DB) error {
	return assignID(&b.ID)
}

// BusinessRole represents a user's permission level within a business.
type BusinessRole string

const (
	BusinessOwner         BusinessRole = "Owner"
	BusinessAdministrator BusinessRole = "Administrator"
	BusinessAccountant    BusinessRole = "Accountant"
	BusinessAuditor       BusinessRole = "Auditor"
	BusinessViewer        BusinessRole = "Viewer"
)

// IsValidBusinessRole checks whether a membership role is supported.
func IsValidBusinessRole(role string) bool {
	switch BusinessRole(role) {
	case BusinessOwner, BusinessAdministrator, BusinessAccountant,
		BusinessAuditor, BusinessViewer:
		return true
	default:
		return false
	}
}

// BusinessMembership connects a user to a business with a specific role.
type BusinessMembership struct {
	ID         string       `json:"id" gorm:"type:uuid;primaryKey"`
	BusinessID string       `json:"business_id" gorm:"type:uuid;not null;uniqueIndex:idx_business_user,priority:1"`
	UserID     string       `json:"user_id" gorm:"type:uuid;not null;uniqueIndex:idx_business_user,priority:2"`
	Role       BusinessRole `json:"role" gorm:"not null"`
	Business   Business     `json:"-" gorm:"foreignKey:BusinessID;references:ID;constraint:OnDelete:RESTRICT"`
	User       User         `json:"-" gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:RESTRICT"`
}

// BeforeSave validates the membership before it is saved.
func (m *BusinessMembership) BeforeSave(tx *gorm.DB) error {
	if !IsValidBusinessRole(string(m.Role)) {
		return errors.New("invalid business membership role")
	}

	return nil
}

// BeforeCreate assigns a UUID when the caller did not provide one.
func (m *BusinessMembership) BeforeCreate(tx *gorm.DB) error {
	return assignID(&m.ID)
}
