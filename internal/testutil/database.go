// Package testutil provides helpers shared by the project's tests.
package testutil

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/talooyweka-source/goledger/internal/models"
)

// NewDB returns a migrated SQLite database backed by a temporary file.
// The file is removed automatically when the test finishes.
func NewDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(
		sqlite.Open(filepath.Join(t.TempDir(), "test.db")+"?_foreign_keys=on"),
		&gorm.Config{
			Logger: logger.Default.LogMode(logger.Silent),
		},
	)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	// Mirror the production connection: SQLite has a single writer, and one
	// connection keeps concurrent writers serialised instead of failing with
	// "database is locked".
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get underlying test database: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	var foreignKeys int

	if err := db.Raw("PRAGMA foreign_keys").Scan(&foreignKeys).Error; err != nil {
		t.Fatalf("check SQLite foreign key enforcement: %v", err)
	}

	if foreignKeys != 1 {
		t.Fatalf("expected SQLite foreign key enforcement to be enabled, got %d", foreignKeys)
	}

	if err := db.AutoMigrate(
		&models.User{},
		&models.Business{},
		&models.BusinessMembership{},
		&models.Account{},
		&models.Transaction{},
		&models.Entry{},
	); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}

	return db
}
