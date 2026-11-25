package models

import "gorm.io/gorm"

// User represents a person who can use GoLedger.
type User struct {
	ID                  string               `json:"id" gorm:"type:uuid;primaryKey"`
	Name                string               `json:"name" gorm:"not null"`
	Email               string               `json:"email" gorm:"uniqueIndex;not null"`
	Password            string               `json:"-" gorm:"not null"`
	BusinessMemberships []BusinessMembership `json:"-" gorm:"foreignKey:UserID;references:ID"`
}

// BeforeCreate assigns a UUID when the caller did not provide one.
func (u *User) BeforeCreate(tx *gorm.DB) error {
	return assignID(&u.ID)
}
