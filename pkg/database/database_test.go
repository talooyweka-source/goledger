package database

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConnectEnablesForeignKeys(t *testing.T) {
	// Ensure the database is closed after the test.
	t.Cleanup(func() {
		if err := Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	// Use an isolated temporary database.
	dbPath := filepath.Join(t.TempDir(), "test.db")

	// Tell Connect where to create the database.
	t.Setenv("DB_PATH", dbPath)

	// Open the database.
	if err := Connect(); err != nil {
		t.Fatalf("connect to database: %v", err)
	}

	if DB == nil {
		t.Fatal("expected DB to be initialized")
	}

	// Ask SQLite whether foreign-key enforcement is enabled.
	var foreignKeys int

	if err := DB.Raw("PRAGMA foreign_keys").Scan(&foreignKeys).Error; err != nil {
		t.Fatalf("check foreign keys: %v", err)
	}

	if foreignKeys != 1 {
		t.Fatalf("expected foreign keys to be enabled, got %d", foreignKeys)
	}

	// Confirm that SQLite created the database file.
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected database file to exist: %v", err)
	}
}

func TestCloseResetsDatabaseHandle(t *testing.T) {
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "close-test.db"))

	if err := Connect(); err != nil {
		t.Fatalf("connect to database: %v", err)
	}

	if err := Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	if DB != nil {
		t.Fatal("expected DB to be nil after closing")
	}
}
