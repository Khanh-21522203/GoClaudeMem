package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// --- Pragmas Tests ---

func TestApplyPragmas(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if err := ApplyPragmas(db); err != nil {
		t.Fatal(err)
	}

	// Verify WAL mode.
	var journalMode string
	db.QueryRow("PRAGMA journal_mode").Scan(&journalMode)
	if journalMode != "wal" {
		t.Errorf("journal_mode = %q, want wal", journalMode)
	}

	// Verify synchronous = NORMAL (1).
	var sync int
	db.QueryRow("PRAGMA synchronous").Scan(&sync)
	if sync != 1 {
		t.Errorf("synchronous = %d, want 1 (NORMAL)", sync)
	}

	// Verify busy_timeout.
	var busyTimeout int
	db.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout)
	if busyTimeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busyTimeout)
	}

	// Verify foreign_keys.
	var fk int
	db.QueryRow("PRAGMA foreign_keys").Scan(&fk)
	if fk != 1 {
		t.Errorf("foreign_keys = %d, want 1", fk)
	}
}

func TestCheckpointPassive(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ApplyPragmas(db)

	// Create a table and insert data to generate WAL.
	db.Exec("CREATE TABLE test (id INTEGER PRIMARY KEY)")
	db.Exec("INSERT INTO test VALUES (1)")

	if err := CheckpointPassive(db); err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointTruncate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ApplyPragmas(db)

	db.Exec("CREATE TABLE test (id INTEGER PRIMARY KEY)")
	db.Exec("INSERT INTO test VALUES (1)")

	if err := CheckpointTruncate(db); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrityCheck(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ApplyPragmas(db)

	db.Exec("CREATE TABLE test (id INTEGER PRIMARY KEY)")

	result, err := IntegrityCheck(db)
	if err != nil {
		t.Fatal(err)
	}
	if result != "ok" {
		t.Errorf("integrity_check = %q, want ok", result)
	}
}

func TestOpenWithPragmas(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := OpenWithPragmas(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Should be in WAL mode.
	var journalMode string
	db.QueryRow("PRAGMA journal_mode").Scan(&journalMode)
	if journalMode != "wal" {
		t.Errorf("journal_mode = %q, want wal", journalMode)
	}
}

// --- Atomic Write Tests ---

func TestAtomicWrite(t *testing.T) {
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")
	targetPath := filepath.Join(dir, "target.json")

	data := []byte(`{"key": "value"}`)
	if err := AtomicWrite(targetPath, data, tmpDir); err != nil {
		t.Fatal(err)
	}

	// Verify target file exists with correct content.
	got, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Errorf("content = %q, want %q", got, data)
	}

	// Verify no temp files left.
	entries, _ := os.ReadDir(tmpDir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("temp file not cleaned: %s", e.Name())
		}
	}
}

func TestAtomicWriteOverwrite(t *testing.T) {
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")
	targetPath := filepath.Join(dir, "target.json")

	// Write initial content.
	AtomicWrite(targetPath, []byte("old"), tmpDir)

	// Overwrite.
	AtomicWrite(targetPath, []byte("new"), tmpDir)

	got, _ := os.ReadFile(targetPath)
	if string(got) != "new" {
		t.Errorf("content = %q, want new", got)
	}
}

func TestAtomicWriteCreatesParentDirs(t *testing.T) {
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")
	targetPath := filepath.Join(dir, "nested", "deep", "target.json")

	if err := AtomicWrite(targetPath, []byte("data"), tmpDir); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "data" {
		t.Errorf("content = %q", got)
	}
}

// --- Log File Management Tests ---

func TestManageLogFile_Disabled(t *testing.T) {
	path, err := ManageLogFile(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if path != "" {
		t.Errorf("expected empty path for disabled logging, got %q", path)
	}
}

func TestManageLogFile_Creates(t *testing.T) {
	logDir := filepath.Join(t.TempDir(), "logs")
	path, err := ManageLogFile(logDir, "test.log")
	if err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Error("expected non-empty path")
	}
	// Directory should exist.
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		t.Error("log directory not created")
	}
}

func TestManageLogFile_Truncates(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "test.log")

	// Create a file > 50 MiB.
	f, _ := os.Create(logPath)
	f.Truncate(51 * 1024 * 1024)
	f.Close()

	path, err := ManageLogFile(logDir, "test.log")
	if err != nil {
		t.Fatal(err)
	}

	info, _ := os.Stat(path)
	if info.Size() != 0 {
		t.Errorf("log file not truncated: size=%d", info.Size())
	}
}

func TestManageLogFile_NoTruncateSmall(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "test.log")

	os.WriteFile(logPath, []byte("small log"), 0o644)

	_, err := ManageLogFile(logDir, "test.log")
	if err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(logPath)
	if string(got) != "small log" {
		t.Error("small log file was modified")
	}
}

func TestOpenLogFile(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "test.log")
	f, err := OpenLogFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	f.WriteString("test line\n")
	f.Close()

	got, _ := os.ReadFile(logPath)
	if string(got) != "test line\n" {
		t.Errorf("content = %q", got)
	}
}

// --- Manifest Cleanup Tests ---

func TestCleanManifests(t *testing.T) {
	dir := t.TempDir()

	// Create 105 manifest files + manifest.json.
	os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0o644)
	for i := 1; i <= 105; i++ {
		name := filepath.Join(dir, "manifest_"+padInt(i)+".json")
		os.WriteFile(name, []byte("{}"), 0o644)
	}

	if err := CleanManifests(dir, 100); err != nil {
		t.Fatal(err)
	}

	entries, _ := os.ReadDir(dir)
	// Should have 100 manifest_NNN.json + 1 manifest.json = 101.
	count := 0
	for _, e := range entries {
		if e.Name() != "manifest.json" {
			count++
		}
	}
	if count > 100 {
		t.Errorf("expected <= 100 manifests, got %d", count)
	}
}

func TestCleanManifests_NoDir(t *testing.T) {
	// Non-existent directory should not error.
	err := CleanManifests("/nonexistent/path", 100)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCleanManifests_UnderLimit(t *testing.T) {
	dir := t.TempDir()
	for i := 1; i <= 5; i++ {
		name := filepath.Join(dir, "manifest_"+padInt(i)+".json")
		os.WriteFile(name, []byte("{}"), 0o644)
	}

	CleanManifests(dir, 100)

	entries, _ := os.ReadDir(dir)
	if len(entries) != 5 {
		t.Errorf("expected 5 manifests, got %d", len(entries))
	}
}

func padInt(n int) string {
	s := ""
	if n < 100 {
		s += "0"
	}
	if n < 10 {
		s += "0"
	}
	s += itoa(n)
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
