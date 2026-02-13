package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

const maxLogFileSize = 50 * 1024 * 1024 // 50 MiB

// ManageLogFile ensures the log directory exists and truncates the log file
// if it exceeds 50 MiB. Returns the log file path if file logging is enabled.
func ManageLogFile(logDir, logFileName string) (string, error) {
	if logFileName == "" {
		return "", nil // file logging not enabled
	}

	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", fmt.Errorf("create log dir: %w", err)
	}

	logPath := filepath.Join(logDir, logFileName)

	// Truncate if exceeds max size.
	info, err := os.Stat(logPath)
	if err == nil && info.Size() > maxLogFileSize {
		if err := os.Truncate(logPath, 0); err != nil {
			return logPath, fmt.Errorf("truncate log file: %w", err)
		}
	}

	return logPath, nil
}

// OpenLogFile opens (or creates) a log file for appending.
func OpenLogFile(logPath string) (*os.File, error) {
	return os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// CleanManifests retains only the last maxRetained manifest files in a directory.
// Files are expected to be named manifest_NNN.json.
func CleanManifests(manifestDir string, maxRetained int) error {
	entries, err := os.ReadDir(manifestDir)
	if err != nil {
		return nil // directory may not exist yet
	}

	var manifests []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && e.Name() != "manifest.json" {
			manifests = append(manifests, e)
		}
	}

	if len(manifests) <= maxRetained {
		return nil
	}

	// Remove oldest (entries are sorted by name, which is generation-ordered).
	toRemove := len(manifests) - maxRetained
	for i := 0; i < toRemove; i++ {
		os.Remove(filepath.Join(manifestDir, manifests[i].Name()))
	}
	return nil
}
