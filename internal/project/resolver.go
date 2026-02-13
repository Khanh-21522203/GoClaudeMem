package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Resolver provides project root resolution and path construction helpers.
// The resolved root is immutable for the lifetime of the process.
type Resolver struct {
	root       string
	storageDir string
}

// NewResolver resolves the project root from the given working directory
// and returns an immutable Resolver.
func NewResolver(cwd string) (*Resolver, error) {
	root, err := resolveRoot(cwd)
	if err != nil {
		return nil, fmt.Errorf("resolve project root: %w", err)
	}

	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("project root does not exist: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("project root is not a directory: %s", root)
	}

	return &Resolver{
		root:       root,
		storageDir: filepath.Join(root, ".goclaudemem"),
	}, nil
}

// Root returns the absolute project root path.
func (r *Resolver) Root() string { return r.root }

// StorageDir returns <root>/.goclaudemem.
func (r *Resolver) StorageDir() string { return r.storageDir }

// MemoryDBPath returns <root>/.goclaudemem/memory.db.
func (r *Resolver) MemoryDBPath() string {
	return filepath.Join(r.storageDir, "memory.db")
}

// IndexDir returns <root>/.goclaudemem/indexes/<indexName>.
func (r *Resolver) IndexDir(indexName string) string {
	return filepath.Join(r.storageDir, "indexes", indexName)
}

// TmpDir returns <root>/.goclaudemem/tmp.
func (r *Resolver) TmpDir() string {
	return filepath.Join(r.storageDir, "tmp")
}

// LogDir returns <root>/.goclaudemem/logs.
func (r *Resolver) LogDir() string {
	return filepath.Join(r.storageDir, "logs")
}

// ConfigPath returns <root>/.goclaudemem/config.json.
func (r *Resolver) ConfigPath() string {
	return filepath.Join(r.storageDir, "config.json")
}

// IsContained checks whether the given path is safely under <root>/.goclaudemem/.
// This is the path traversal guard called before every file open/create/delete.
func (r *Resolver) IsContained(path string) bool {
	return IsContained(r.storageDir, path)
}

// IsContained checks whether target is under base directory.
func IsContained(base, target string) bool {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	absBase = filepath.Clean(absBase)
	absTarget = filepath.Clean(absTarget)
	return strings.HasPrefix(absTarget, absBase+string(filepath.Separator))
}

// EnsureStorageDirs creates the .goclaudemem directory tree if absent.
func (r *Resolver) EnsureStorageDirs() error {
	dirs := []string{
		r.storageDir,
		filepath.Join(r.storageDir, "indexes"),
		r.TmpDir(),
		r.LogDir(),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
	return nil
}

// EnsureGitignore appends .goclaudemem/ to .gitignore if not already present.
func (r *Resolver) EnsureGitignore() error {
	gitignorePath := filepath.Join(r.root, ".gitignore")
	entry := ".goclaudemem/"

	data, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	if strings.Contains(string(data), entry) {
		return nil
	}

	f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	// Add newline before entry if file doesn't end with one.
	if len(data) > 0 && data[len(data)-1] != '\n' {
		if _, err := f.WriteString("\n"); err != nil {
			return err
		}
	}
	_, err = f.WriteString(entry + "\n")
	return err
}

// CleanTmp removes stale contents from the tmp directory.
func (r *Resolver) CleanTmp() error {
	tmpDir := r.TmpDir()
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(tmpDir, entry.Name())
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("clean tmp %s: %w", path, err)
		}
	}
	return nil
}

// resolveRoot determines the project root using git or falling back to cwd.
func resolveRoot(cwd string) (string, error) {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)

	// Try git rev-parse --show-toplevel.
	gitRoot, err := gitToplevel(abs)
	if err == nil && gitRoot != "" {
		info, statErr := os.Stat(gitRoot)
		if statErr == nil && info.IsDir() {
			return filepath.Clean(gitRoot), nil
		}
	}

	// Fallback to cwd.
	return abs, nil
}

// gitToplevel runs git rev-parse --show-toplevel in the given directory.
func gitToplevel(dir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
