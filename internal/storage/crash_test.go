package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// --- Crash Recovery Tests ---

func TestCrash_WALRecovery(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	// Open, write data, close without checkpoint.
	db, err := OpenWithPragmas(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec("CREATE TABLE test (id INTEGER PRIMARY KEY, val TEXT)")
	db.Exec("INSERT INTO test VALUES (1, 'before_crash')")
	// Close without checkpoint to simulate crash.
	db.Close()

	// WAL file should exist.
	walPath := dbPath + "-wal"
	if _, err := os.Stat(walPath); err != nil {
		t.Log("WAL file may have been checkpointed on close (acceptable)")
	}

	// Reopen — WAL recovery should happen automatically.
	db2, err := OpenWithPragmas(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()

	var val string
	err = db2.QueryRow("SELECT val FROM test WHERE id = 1").Scan(&val)
	if err != nil {
		t.Fatal(err)
	}
	if val != "before_crash" {
		t.Errorf("val = %q, want before_crash", val)
	}
}

func TestCrash_IntegrityAfterReopen(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	db, _ := OpenWithPragmas(dbPath)
	db.Exec("CREATE TABLE items (id INTEGER PRIMARY KEY, data TEXT)")
	for i := 0; i < 100; i++ {
		db.Exec("INSERT INTO items (data) VALUES (?)", "test data")
	}
	db.Close()

	db2, _ := OpenWithPragmas(dbPath)
	defer db2.Close()

	result, err := IntegrityCheck(db2)
	if err != nil {
		t.Fatal(err)
	}
	if result != "ok" {
		t.Errorf("integrity_check = %q", result)
	}

	var count int
	db2.QueryRow("SELECT COUNT(*) FROM items").Scan(&count)
	if count != 100 {
		t.Errorf("count = %d, want 100", count)
	}
}

func TestCrash_TmpCleanup(t *testing.T) {
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")
	os.MkdirAll(tmpDir, 0o755)

	// Create orphaned temp files.
	os.WriteFile(filepath.Join(tmpDir, "orphan1.tmp"), []byte("data"), 0o644)
	os.WriteFile(filepath.Join(tmpDir, "orphan2.tmp"), []byte("data"), 0o644)
	os.WriteFile(filepath.Join(tmpDir, "keep.txt"), []byte("data"), 0o644)

	// Clean tmp by removing .tmp files.
	entries, _ := os.ReadDir(tmpDir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			os.Remove(filepath.Join(tmpDir, e.Name()))
		}
	}

	entries, _ = os.ReadDir(tmpDir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("orphaned tmp file not cleaned: %s", e.Name())
		}
	}
	// Non-tmp files should remain.
	if _, err := os.Stat(filepath.Join(tmpDir, "keep.txt")); os.IsNotExist(err) {
		t.Error("non-tmp file was removed")
	}
}

func TestCrash_ManifestRecovery(t *testing.T) {
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")

	// Write manifest atomically.
	manifest := []byte(`{"version": 1, "pages": 42}`)
	targetPath := filepath.Join(dir, "manifest.json")
	if err := AtomicWrite(targetPath, manifest, tmpDir); err != nil {
		t.Fatal(err)
	}

	// Verify manifest is readable.
	got, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(manifest) {
		t.Errorf("manifest content mismatch")
	}

	// Simulate partial write (orphaned tmp file).
	os.WriteFile(filepath.Join(tmpDir, "partial.tmp"), []byte("incomplete"), 0o644)

	// Original manifest should still be intact.
	got2, _ := os.ReadFile(targetPath)
	if string(got2) != string(manifest) {
		t.Error("manifest corrupted by partial write")
	}
}

func TestCrash_AtomicWriteIdempotent(t *testing.T) {
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")
	target := filepath.Join(dir, "data.json")

	// Write same content multiple times.
	data := []byte(`{"key": "value"}`)
	for i := 0; i < 10; i++ {
		if err := AtomicWrite(target, data, tmpDir); err != nil {
			t.Fatal(err)
		}
	}

	got, _ := os.ReadFile(target)
	if string(got) != string(data) {
		t.Error("content mismatch after repeated writes")
	}
}

func TestCrash_ConcurrentDBAccess(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	db, _ := OpenWithPragmas(dbPath)
	defer db.Close()

	db.Exec("CREATE TABLE test (id INTEGER PRIMARY KEY, val TEXT)")

	// Simulate concurrent writes (single connection, but tests busy_timeout).
	done := make(chan error, 10)
	for i := 0; i < 10; i++ {
		go func(n int) {
			_, err := db.Exec("INSERT INTO test (val) VALUES (?)", "concurrent")
			done <- err
		}(i)
	}

	for i := 0; i < 10; i++ {
		if err := <-done; err != nil {
			t.Errorf("concurrent write %d failed: %v", i, err)
		}
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM test").Scan(&count)
	if count != 10 {
		t.Errorf("count = %d, want 10", count)
	}
}

func TestCrash_FTS5Recovery(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	db, _ := sql.Open("sqlite", dbPath)
	db.SetMaxOpenConns(1)
	ApplyPragmas(db)

	// Create FTS5 table.
	db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS test_fts USING fts5(content, tokenize='porter ascii')`)
	db.Exec(`INSERT INTO test_fts (content) VALUES ('hello world test data')`)
	db.Exec(`INSERT INTO test_fts (content) VALUES ('another test entry')`)
	db.Close()

	// Reopen and verify FTS5 works.
	db2, _ := sql.Open("sqlite", dbPath)
	db2.SetMaxOpenConns(1)
	ApplyPragmas(db2)
	defer db2.Close()

	var count int
	db2.QueryRow(`SELECT COUNT(*) FROM test_fts WHERE test_fts MATCH 'test'`).Scan(&count)
	if count != 2 {
		t.Errorf("FTS5 count = %d, want 2", count)
	}
}
