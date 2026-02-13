package pageindex

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultExclusions are directory/file patterns excluded by default.
var DefaultExclusions = []string{
	".goclaudemem/",
	".git/",
	"node_modules/",
	"vendor/",
	"__pycache__/",
	".venv/",
	"venv/",
	"build/",
	"dist/",
	"out/",
	".next/",
	".nuxt/",
	"target/",
}

// DefaultFileExclusions are file-level glob patterns excluded by default.
var DefaultFileExclusions = []string{
	"*.min.js",
	"*.min.css",
	"*.lock",
	"*-lock.*",
	"*.pb.go",
	"*_generated.*",
}

// ScanResult holds the result of scanning a single file.
type ScanResult struct {
	RelPath      string
	AbsPath      string
	Size         int64
	ModTime      int64
	IsEligible   bool
	SkipReason   string
}

// ScanFiles walks the project directory and returns eligible file paths.
func ScanFiles(projectRoot string, exclusions []string, maxFileSize int64) ([]ScanResult, error) {
	if exclusions == nil {
		exclusions = DefaultExclusions
	}

	var results []ScanResult

	err := filepath.WalkDir(projectRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip errors
		}

		relPath, _ := filepath.Rel(projectRoot, path)
		relPath = filepath.ToSlash(relPath)

		if d.IsDir() {
			if shouldExcludeDir(relPath, exclusions) {
				return filepath.SkipDir
			}
			return nil
		}

		// Check file exclusions.
		if shouldExcludeFile(relPath) {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		result := ScanResult{
			RelPath:    relPath,
			AbsPath:    path,
			Size:       info.Size(),
			ModTime:    info.ModTime().UnixMilli(),
			IsEligible: true,
		}

		// Size check.
		if info.Size() > maxFileSize {
			result.IsEligible = false
			result.SkipReason = "exceeds max file size"
			results = append(results, result)
			return nil
		}

		// Symlink check: don't follow symlinks outside project root.
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := filepath.EvalSymlinks(path)
			if err != nil || !strings.HasPrefix(target, projectRoot) {
				result.IsEligible = false
				result.SkipReason = "symlink outside project"
				results = append(results, result)
				return nil
			}
		}

		// Binary check (deferred to indexing time to avoid reading here).
		results = append(results, result)
		return nil
	})

	return results, err
}

// IsBinary checks if the first 512 bytes contain null bytes.
func IsBinary(data []byte) bool {
	check := data
	if len(check) > 512 {
		check = check[:512]
	}
	for _, b := range check {
		if b == 0 {
			return true
		}
	}
	return false
}

func shouldExcludeDir(relPath string, exclusions []string) bool {
	parts := strings.Split(relPath, "/")
	for _, part := range parts {
		for _, excl := range exclusions {
			// Match directory name with trailing slash stripped.
			exclName := strings.TrimSuffix(excl, "/")
			if part == exclName {
				return true
			}
		}
	}
	return false
}

func shouldExcludeFile(relPath string) bool {
	base := filepath.Base(relPath)
	for _, pattern := range DefaultFileExclusions {
		if matched, _ := filepath.Match(pattern, base); matched {
			return true
		}
	}
	return false
}
