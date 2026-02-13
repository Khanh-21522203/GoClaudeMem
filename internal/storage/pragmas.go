package storage

import (
	"database/sql"
	"fmt"
)

// ApplyPragmas applies the standard SQLite pragmas for crash safety and performance.
// Must be called on every new connection before any queries.
func ApplyPragmas(db *sql.DB) error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
		"PRAGMA wal_autocheckpoint = 1000",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA cache_size = -8192",
		"PRAGMA foreign_keys = ON",
		"PRAGMA mmap_size = 268435456",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			return fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}
	return nil
}

// CheckpointPassive runs a passive WAL checkpoint (non-blocking).
func CheckpointPassive(db *sql.DB) error {
	_, err := db.Exec("PRAGMA wal_checkpoint(PASSIVE)")
	return err
}

// CheckpointTruncate runs a truncate WAL checkpoint (blocks briefly, reclaims space).
func CheckpointTruncate(db *sql.DB) error {
	_, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// IntegrityCheck runs SQLite's built-in integrity check.
func IntegrityCheck(db *sql.DB) (string, error) {
	var result string
	err := db.QueryRow("PRAGMA integrity_check").Scan(&result)
	return result, err
}

// OpenWithPragmas opens a SQLite database and applies standard pragmas.
func OpenWithPragmas(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db %q: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := ApplyPragmas(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
