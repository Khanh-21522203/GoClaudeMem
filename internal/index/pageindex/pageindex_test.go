package pageindex

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"GoClaudeMem/internal/index"
)

func setupTestProject(t *testing.T) (projectRoot, storageDir string) {
	t.Helper()
	projectRoot = t.TempDir()
	storageDir = filepath.Join(projectRoot, ".goclaudemem", "indexes", "pageindex")

	// Create test files.
	writeFile(t, projectRoot, "main.go", `package main

import "fmt"

func main() {
	fmt.Println("hello world")
}

func helper() string {
	return "helper function"
}
`)
	writeFile(t, projectRoot, "README.md", `# Test Project

## Overview

This is a test project for PageIndex.

## Features

- Feature one
- Feature two
`)
	writeFile(t, projectRoot, "internal/auth/middleware.go", `package auth

import "context"

func ValidateToken(ctx context.Context, token string) bool {
	// validate JWT token
	return token != ""
}

func RefreshToken(ctx context.Context, token string) (string, error) {
	return "new-token", nil
}
`)
	writeFile(t, projectRoot, "utils.py", `def process_data(data):
    """Process the input data."""
    return [x * 2 for x in data]

class DataProcessor:
    def __init__(self):
        self.cache = {}
`)
	return
}

func writeFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	absPath := filepath.Join(root, relPath)
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestPageIndex(t *testing.T) (*PageIndex, string) {
	t.Helper()
	projectRoot, storageDir := setupTestProject(t)
	pi := New(storageDir, projectRoot, 10*1024*1024, 32*1024)
	if err := pi.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pi.store.Close() })
	return pi, projectRoot
}

func TestPageIndex_IndexInfo(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	info := pi.IndexInfo()
	if info.Name != "pageindex" {
		t.Errorf("Name = %q", info.Name)
	}
	if info.Version != "0.1.0" {
		t.Errorf("Version = %q", info.Version)
	}
	if len(info.Capabilities) == 0 {
		t.Error("no capabilities")
	}
}

func TestPageIndex_Build_Full(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	report, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})
	if err != nil {
		t.Fatal(err)
	}
	if report.IndexName != "pageindex" {
		t.Errorf("IndexName = %q", report.IndexName)
	}
	if report.FilesScanned == 0 {
		t.Error("no files scanned")
	}
	if report.EntriesAdded == 0 {
		t.Error("no entries added")
	}
	if report.Generation != 1 {
		t.Errorf("Generation = %d, want 1", report.Generation)
	}
}

func TestPageIndex_Build_Incremental(t *testing.T) {
	pi, projectRoot := newTestPageIndex(t)
	ctx := context.Background()

	// First build.
	report1, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildIncremental})
	if err != nil {
		t.Fatal(err)
	}
	firstAdded := report1.EntriesAdded

	// Second build without changes — should skip all files.
	report2, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildIncremental})
	if err != nil {
		t.Fatal(err)
	}
	if report2.EntriesAdded != 0 {
		t.Errorf("incremental re-build added %d entries (expected 0)", report2.EntriesAdded)
	}

	// Add a new file and rebuild.
	writeFile(t, projectRoot, "new_file.go", `package main

func NewFunction() {
	// new code
}
`)
	report3, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildIncremental})
	if err != nil {
		t.Fatal(err)
	}
	if report3.EntriesAdded == 0 {
		t.Error("expected new entries after adding file")
	}
	_ = firstAdded
}

func TestPageIndex_Build_Validate(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	// Build first.
	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Validate.
	report, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildValidate})
	if err != nil {
		t.Fatal(err)
	}
	if report.Mode != index.BuildValidate {
		t.Errorf("Mode = %d, want Validate", report.Mode)
	}
	if report.FilesScanned == 0 {
		t.Error("no files scanned during validation")
	}
}

func TestPageIndex_Build_WithScope(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	report, err := pi.Build(ctx, index.BuildScope{Extensions: []string{".go"}}, index.BuildOpts{Mode: index.BuildFull})
	if err != nil {
		t.Fatal(err)
	}
	if report.FilesScanned == 0 {
		t.Error("no files scanned")
	}
}

func TestPageIndex_Query(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	result, err := pi.Query(ctx, "hello world", index.QueryOpts{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Results) == 0 {
		t.Error("expected search results for 'hello world'")
	}
	for _, r := range result.Results {
		if r.Score <= 0 {
			t.Errorf("score should be > 0, got %f", r.Score)
		}
		if r.ID == "" {
			t.Error("empty page ID")
		}
	}
}

func TestPageIndex_Query_PathFilter(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	result, err := pi.Query(ctx, "token", index.QueryOpts{
		Limit:   10,
		Filters: map[string]string{"path_prefix": "internal/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range result.Results {
		fp, ok := r.Metadata["file_path"].(string)
		if ok && !strings.HasPrefix(fp, "internal/") {
			t.Errorf("result file_path %q doesn't match path_prefix", fp)
		}
	}
}

func TestPageIndex_Query_ExtensionFilter(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	result, err := pi.Query(ctx, "function", index.QueryOpts{
		Limit:   10,
		Filters: map[string]string{"extensions": "py"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range result.Results {
		fp, ok := r.Metadata["file_path"].(string)
		if ok && !strings.HasSuffix(fp, ".py") {
			t.Errorf("result file_path %q doesn't match extension filter", fp)
		}
	}
}

func TestPageIndex_Query_EmptyIndex(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	result, err := pi.Query(ctx, "anything", index.QueryOpts{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 0 {
		t.Errorf("expected 0 results on empty index, got %d", len(result.Results))
	}
}

func TestPageIndex_Get(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Search to get a page ID.
	result, _ := pi.Query(ctx, "hello", index.QueryOpts{Limit: 1})
	if len(result.Results) == 0 {
		t.Skip("no results to get")
	}

	pageID := result.Results[0].ID
	item, err := pi.Get(ctx, pageID, index.GetOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != pageID {
		t.Errorf("ID = %q, want %q", item.ID, pageID)
	}
	if item.Content == "" {
		t.Error("empty content")
	}
	if item.TotalChunks < 1 {
		t.Errorf("TotalChunks = %d", item.TotalChunks)
	}
}

func TestPageIndex_Get_NotFound(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	_, err := pi.Get(ctx, "nonexistent", index.GetOpts{})
	if err == nil {
		t.Error("expected error for nonexistent page")
	}
}

func TestPageIndex_Status_Empty(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	health, err := pi.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if health.Name != "pageindex" {
		t.Errorf("Name = %q", health.Name)
	}
	if health.Status != index.IndexEmpty {
		t.Errorf("Status = %v, want IndexEmpty", health.Status)
	}
}

func TestPageIndex_Status_AfterBuild(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	health, err := pi.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if health.Status != index.IndexReady {
		t.Errorf("Status = %v, want IndexReady", health.Status)
	}
	if health.EntryCount == 0 {
		t.Error("EntryCount should be > 0 after build")
	}
}

func TestPageIndex_Compact(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	report, err := pi.Compact(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if report.IndexName != "pageindex" {
		t.Errorf("IndexName = %q", report.IndexName)
	}
}

func TestPageIndex_Purge(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	if err := pi.Purge(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestPageIndex_Update(t *testing.T) {
	pi, projectRoot := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Add a new file.
	writeFile(t, projectRoot, "updated.go", `package main

func UpdatedFunc() {
	// new content for update test
}
`)

	report, err := pi.Update(ctx, index.Changeset{
		Added:  []string{"updated.go"},
		Source: "hook:PostToolUse",
	}, index.UpdateOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if report.EntriesAdded == 0 {
		t.Error("expected entries added from update")
	}

	// Search for the new content.
	result, _ := pi.Query(ctx, "UpdatedFunc", index.QueryOpts{Limit: 10})
	if len(result.Results) == 0 {
		t.Error("expected to find UpdatedFunc after update")
	}
}

func TestPageIndex_DeletedFile(t *testing.T) {
	pi, projectRoot := newTestPageIndex(t)
	ctx := context.Background()

	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Delete a file.
	os.Remove(filepath.Join(projectRoot, "utils.py"))

	// Rebuild — should remove pages for deleted file.
	report, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildIncremental})
	if err != nil {
		t.Fatal(err)
	}
	if report.EntriesRemoved == 0 {
		t.Error("expected entries removed for deleted file")
	}
}
