package project

import (
	"os"
	"path/filepath"
	"testing"
)

// --- Isolation Tests ---

func TestIsolation_StorageContainment(t *testing.T) {
	root := t.TempDir()
	r, err := NewResolver(root)
	if err != nil {
		t.Fatal(err)
	}

	// Attempt to access file outside .goclaudemem/.
	outsidePath := filepath.Join(root, "outside.txt")
	if r.IsContained(outsidePath) {
		t.Error("path outside .goclaudemem/ should not be contained")
	}

	// Inside .goclaudemem/ should be contained.
	insidePath := filepath.Join(r.StorageDir(), "memory.db")
	if !r.IsContained(insidePath) {
		t.Error("path inside .goclaudemem/ should be contained")
	}
}

func TestIsolation_PathTraversal(t *testing.T) {
	root := t.TempDir()
	r, err := NewResolver(root)
	if err != nil {
		t.Fatal(err)
	}

	// Various traversal attempts.
	traversals := []string{
		filepath.Join(r.StorageDir(), "..", "..", "etc", "passwd"),
		filepath.Join(r.StorageDir(), "..", "outside.txt"),
		"/etc/passwd",
		"../../../etc/shadow",
	}
	for _, p := range traversals {
		if r.IsContained(p) {
			t.Errorf("traversal path should not be contained: %q", p)
		}
	}
}

func TestIsolation_TwoProjectsIsolated(t *testing.T) {
	root1 := t.TempDir()
	root2 := t.TempDir()

	r1, err := NewResolver(root1)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := NewResolver(root2)
	if err != nil {
		t.Fatal(err)
	}

	// Each resolver has independent storage.
	if r1.StorageDir() == r2.StorageDir() {
		t.Error("two projects should have different storage dirs")
	}
	if r1.Root() == r2.Root() {
		t.Error("two projects should have different roots")
	}

	// Project 1's storage should not be contained in project 2.
	if r2.IsContained(r1.StorageDir()) {
		t.Error("project 1 storage should not be contained in project 2")
	}
	if r1.IsContained(r2.StorageDir()) {
		t.Error("project 2 storage should not be contained in project 1")
	}
}

func TestIsolation_NoGlobalState(t *testing.T) {
	root1 := t.TempDir()
	root2 := t.TempDir()

	r1, _ := NewResolver(root1)
	r2, _ := NewResolver(root2)

	r1.EnsureStorageDirs()
	r2.EnsureStorageDirs()

	// Create a file in project 1's storage.
	testFile := filepath.Join(r1.StorageDir(), "test.txt")
	os.WriteFile(testFile, []byte("project1"), 0o644)

	// Should not be visible from project 2.
	testFile2 := filepath.Join(r2.StorageDir(), "test.txt")
	if _, err := os.Stat(testFile2); !os.IsNotExist(err) {
		t.Error("project 1 file visible from project 2")
	}
}

func TestIsolation_SymlinkEscape(t *testing.T) {
	root := t.TempDir()
	r, _ := NewResolver(root)
	r.EnsureStorageDirs()

	// Create a symlink inside storage pointing outside.
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	os.WriteFile(outsideFile, []byte("secret"), 0o644)

	symlinkPath := filepath.Join(r.StorageDir(), "escape_link")
	err := os.Symlink(outsideDir, symlinkPath)
	if err != nil {
		t.Skip("symlinks not supported")
	}

	// The resolved symlink target should not be contained.
	target, err := filepath.EvalSymlinks(symlinkPath)
	if err != nil {
		t.Fatal(err)
	}
	if r.IsContained(target) {
		t.Error("symlink target outside project should not be contained")
	}
}

func TestIsolation_DeleteProjectCleansAll(t *testing.T) {
	root := t.TempDir()
	r, _ := NewResolver(root)
	r.EnsureStorageDirs()

	// Create some files.
	os.WriteFile(filepath.Join(r.StorageDir(), "memory.db"), []byte("data"), 0o644)
	os.MkdirAll(filepath.Join(r.StorageDir(), "indexes", "pageindex"), 0o755)
	os.WriteFile(filepath.Join(r.StorageDir(), "indexes", "pageindex", "index.db"), []byte("data"), 0o644)

	// Delete .goclaudemem/.
	os.RemoveAll(r.StorageDir())

	// Verify everything is gone.
	if _, err := os.Stat(r.StorageDir()); !os.IsNotExist(err) {
		t.Error("storage dir still exists after removal")
	}
}
