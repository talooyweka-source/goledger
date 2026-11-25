// Package database manages the application's database connection.
package database

import (
	"errors"
	"fmt"
	"os"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB is the shared database handle used across the application.
// It is set by Connect and must not be used before Connect succeeds.
var DB *gorm.DB

// Connect opens the SQLite database and stores the handle in DB.
// The file path is read from DB_PATH and defaults to goledger.db.
func Connect() error {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "goledger.db"
	}

	db, err := gorm.Open(sqlite.Open(path+"?_foreign_keys=on"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return fmt.Errorf("open database %q: %w", path, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get underlying sql database: %w", err)
	}

	// SQLite allows only one writer at a time, so keep a single connection.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(time.Hour)

	var foreignKeys int

	if err := db.Raw("PRAGMA foreign_keys").Scan(&foreignKeys).Error; err != nil {
		sqlDB.Close()
		return fmt.Errorf("check SQLite foreign key enforcement: %w", err)
	}

	if foreignKeys != 1 {
		sqlDB.Close()
		return errors.New("SQLite foreign key enforcement is disabled")
	}

	DB = db
	return nil
}

// Close releases the underlying connection pool. It is safe to call when no
// connection is open, and leaves DB nil so a later Connect can be used again.
func Close() error {
	if DB == nil {
		return nil
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("get underlying sql database: %w", err)
	}

	if err := sqlDB.Close(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}

	DB = nil
	return nil
}

// Migrate applies GORM schema migrations for the given models.
func Migrate(models ...interface{}) error {
	if DB == nil {
		return errors.New("database is not connected")
	}
	return DB.AutoMigrate(models...)
}
