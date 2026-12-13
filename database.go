package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openDatabase(path string) (*gorm.DB, error) {
	if strings.TrimSpace(path) == "" || path == ":memory:" {
		return nil, errors.New("database path must be a nonempty file path")
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	return db, nil
}

func migrate(db *gorm.DB) error {
	var migrationTableCount int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'").Scan(&migrationTableCount).Error; err != nil {
		return fmt.Errorf("inspect migration history: %w", err)
	}
	if migrationTableCount > 0 {
		var count int64
		if err := db.Table("schema_migrations").Where("version = ?", "001_after_sales").Count(&count).Error; err != nil {
			return fmt.Errorf("read migration history: %w", err)
		}
		if count > 0 {
			return nil
		}
		var unknownCount int64
		if err := db.Table("schema_migrations").Where("version <> ?", "001_after_sales").Count(&unknownCount).Error; err != nil {
			return fmt.Errorf("read migration history: %w", err)
		}
		if unknownCount > 0 {
			return errors.New("database contains migration history not owned by this course")
		}
	}
	var existingTables int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name <> 'schema_migrations'").Scan(&existingTables).Error; err != nil {
		return fmt.Errorf("inspect existing tables: %w", err)
	}
	if existingTables > 0 {
		return errors.New("refusing initial course migration on a nonempty, unversioned database")
	}
	data, err := os.ReadFile("migrations/001_after_sales.sql")
	if err != nil {
		return fmt.Errorf("read migration: %w", err)
	}
	statements := strings.Split(string(data), ";")
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`).Error; err != nil {
			return fmt.Errorf("create migration table: %w", err)
		}
		for _, statement := range statements {
			if statement = strings.TrimSpace(statement); statement != "" {
				if err := tx.Exec(statement).Error; err != nil {
					return fmt.Errorf("apply migration: %w", err)
				}
			}
		}
		return tx.Exec("INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)", "001_after_sales", time.Now().UTC().Format(time.RFC3339Nano)).Error
	})
}
