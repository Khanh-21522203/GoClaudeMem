package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// AtomicWrite writes data to the target path using the atomic write pattern:
// 1. Write to tmpDir/<random>.tmp
// 2. fsync the file
// 3. Rename to target path
// 4. fsync the parent directory
func AtomicWrite(targetPath string, data []byte, tmpDir string) error {
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return fmt.Errorf("create tmp dir: %w", err)
	}

	// Generate random temp filename.
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Errorf("generate random name: %w", err)
	}
	tmpPath := filepath.Join(tmpDir, hex.EncodeToString(buf[:])+".tmp")

	// Write to temp file.
	f, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("write temp file: %w", err)
	}

	// fsync the file.
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("fsync temp file: %w", err)
	}
	f.Close()

	// Ensure target directory exists.
	targetDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("create target dir: %w", err)
	}

	// Rename temp → target (atomic on most filesystems).
	if err := os.Rename(tmpPath, targetPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename temp to target: %w", err)
	}

	// fsync the parent directory.
	if err := fsyncDir(targetDir); err != nil {
		// Non-fatal: the rename succeeded, data is safe.
		return nil
	}

	return nil
}

// fsyncDir opens a directory and calls fsync on it.
func fsyncDir(dirPath string) error {
	d, err := os.Open(dirPath)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
