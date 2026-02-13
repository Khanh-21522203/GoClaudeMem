package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewResolver_ValidDir(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Root() == "" {
		t.Error("root is empty")
	}
	if !filepath.IsAbs(r.Root()) {
		t.Errorf("root is not absolute: %s", r.Root())
	}
}

func TestNewResolver_NonexistentDir(t *testing.T) {
	_, err := NewResolver("/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Error("expected error for nonexistent directory")
	}
}

func TestResolver_Paths(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}

	root := r.Root()

	if r.StorageDir() != filepath.Join(root, ".goclaudemem") {
		t.Errorf("StorageDir = %q", r.StorageDir())
	}
	if r.MemoryDBPath() != filepath.Join(root, ".goclaudemem", "memory.db") {
		t.Errorf("MemoryDBPath = %q", r.MemoryDBPath())
	}
	if r.IndexDir("pageindex") != filepath.Join(root, ".goclaudemem", "indexes", "pageindex") {
		t.Errorf("IndexDir = %q", r.IndexDir("pageindex"))
	}
	if r.TmpDir() != filepath.Join(root, ".goclaudemem", "tmp") {
		t.Errorf("TmpDir = %q", r.TmpDir())
	}
	if r.LogDir() != filepath.Join(root, ".goclaudemem", "logs") {
		t.Errorf("LogDir = %q", r.LogDir())
	}
	if r.ConfigPath() != filepath.Join(root, ".goclaudemem", "config.json") {
		t.Errorf("ConfigPath = %q", r.ConfigPath())
	}
}

func TestIsContained(t *testing.T) {
	tests := []struct {
		base   string
		target string
		want   bool
	}{
		{"/home/user/.goclaudemem", "/home/user/.goclaudemem/memory.db", true},
		{"/home/user/.goclaudemem", "/home/user/.goclaudemem/indexes/pg/db", true},
		{"/home/user/.goclaudemem", "/home/user/.goclaudemem", false}, // exact match, not under
		{"/home/user/.goclaudemem", "/home/user/other", false},
		{"/home/user/.goclaudemem", "/home/user/.goclaudemem/../../../etc/passwd", false},
		{"/home/user/.goclaudemem", "/etc/passwd", false},
	}
	for _, tt := range tests {
		got := IsContained(tt.base, tt.target)
		if got != tt.want {
			t.Errorf("IsContained(%q, %q) = %v, want %v", tt.base, tt.target, got, tt.want)
		}
	}
}

func TestResolver_IsContained(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}

	if !r.IsContained(filepath.Join(r.StorageDir(), "memory.db")) {
		t.Error("memory.db should be contained")
	}
	if r.IsContained("/etc/passwd") {
		t.Error("/etc/passwd should not be contained")
	}
	// Path traversal attack.
	if r.IsContained(filepath.Join(r.StorageDir(), "..", "..", "etc", "passwd")) {
		t.Error("path traversal should not be contained")
	}
}

func TestResolver_EnsureStorageDirs(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.EnsureStorageDirs(); err != nil {
		t.Fatal(err)
	}

	// Verify directories exist.
	for _, d := range []string{r.StorageDir(), r.TmpDir(), r.LogDir()} {
		info, err := os.Stat(d)
		if err != nil {
			t.Errorf("directory %s does not exist: %v", d, err)
		} else if !info.IsDir() {
			t.Errorf("%s is not a directory", d)
		}
	}

	indexesDir := filepath.Join(r.StorageDir(), "indexes")
	info, err := os.Stat(indexesDir)
	if err != nil {
		t.Errorf("indexes dir does not exist: %v", err)
	} else if !info.IsDir() {
		t.Errorf("indexes is not a directory")
	}
}

func TestResolver_EnsureGitignore_NewFile(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.EnsureGitignore(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), ".goclaudemem/") {
		t.Error(".gitignore does not contain .goclaudemem/")
	}
}

func TestResolver_EnsureGitignore_ExistingFile(t *testing.T) {
	dir := t.TempDir()
	gitignore := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(gitignore, []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.EnsureGitignore(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(gitignore)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "node_modules/") {
		t.Error("existing content lost")
	}
	if !strings.Contains(content, ".goclaudemem/") {
		t.Error(".goclaudemem/ not appended")
	}
}

func TestResolver_EnsureGitignore_AlreadyPresent(t *testing.T) {
	dir := t.TempDir()
	gitignore := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(gitignore, []byte(".goclaudemem/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.EnsureGitignore(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(gitignore)
	if err != nil {
		t.Fatal(err)
	}
	// Should not duplicate.
	if strings.Count(string(data), ".goclaudemem/") != 1 {
		t.Error(".goclaudemem/ duplicated")
	}
}

func TestResolver_CleanTmp(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.EnsureStorageDirs(); err != nil {
		t.Fatal(err)
	}

	// Create stale tmp files.
	tmpFile := filepath.Join(r.TmpDir(), "stale.tmp")
	if err := os.WriteFile(tmpFile, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmpSubDir := filepath.Join(r.TmpDir(), "subdir")
	if err := os.MkdirAll(tmpSubDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := r.CleanTmp(); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(r.TmpDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("tmp dir not empty: %d entries", len(entries))
	}
}

func TestResolver_CleanTmp_NoDir(t *testing.T) {
	dir := t.TempDir()
	r, err := NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Don't create dirs — CleanTmp should not error.
	if err := r.CleanTmp(); err != nil {
		t.Fatal(err)
	}
}
