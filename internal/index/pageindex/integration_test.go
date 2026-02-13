package pageindex

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"GoClaudeMem/internal/index"
)

func TestIntegration_ConcurrentSearchAndBuild(t *testing.T) {
	pi, projectRoot := newTestPageIndex(t)
	ctx := context.Background()

	// Initial build.
	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	var wg sync.WaitGroup
	errs := make(chan error, 20)

	// Concurrent searches while building.
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := pi.Query(ctx, "hello", index.QueryOpts{Limit: 10})
			if err != nil {
				errs <- err
			}
		}()
	}

	// Concurrent build.
	wg.Add(1)
	go func() {
		defer wg.Done()
		writeFile(t, projectRoot, "concurrent.go", `package main
func Concurrent() { /* concurrent build test */ }
`)
		_, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildIncremental})
		if err != nil {
			errs <- err
		}
	}()

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("concurrent error: %v", err)
	}
}

func TestIntegration_BuildThenSearchThenUpdate(t *testing.T) {
	pi, projectRoot := newTestPageIndex(t)
	ctx := context.Background()

	// Full build.
	report, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})
	if err != nil {
		t.Fatal(err)
	}
	initialEntries := report.EntriesAdded

	// Search.
	result, _ := pi.Query(ctx, "hello", index.QueryOpts{Limit: 10})
	if len(result.Results) == 0 {
		t.Error("no results after build")
	}

	// Add file and update.
	writeFile(t, projectRoot, "extra.go", `package main
func ExtraFunction() { /* extra content for search */ }
`)
	updateReport, err := pi.Update(ctx, index.Changeset{
		Added:  []string{"extra.go"},
		Source: "test",
	}, index.UpdateOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if updateReport.EntriesAdded == 0 {
		t.Error("update should add entries")
	}

	// Search for new content.
	result2, _ := pi.Query(ctx, "ExtraFunction", index.QueryOpts{Limit: 10})
	if len(result2.Results) == 0 {
		t.Error("new content not found after update")
	}

	_ = initialEntries
}

func TestIntegration_ModifyFileContent(t *testing.T) {
	pi, projectRoot := newTestPageIndex(t)
	ctx := context.Background()

	// Build.
	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Modify existing file.
	writeFile(t, projectRoot, "main.go", `package main

import "fmt"

func main() {
	fmt.Println("modified content unique_marker_xyz")
}
`)

	// Incremental rebuild should detect the change.
	report, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildIncremental})
	if err != nil {
		t.Fatal(err)
	}
	if report.EntriesUpdated == 0 && report.EntriesAdded == 0 {
		t.Error("expected entries updated/added after file modification")
	}

	// Search for modified content.
	result, _ := pi.Query(ctx, "unique_marker_xyz", index.QueryOpts{Limit: 10})
	if len(result.Results) == 0 {
		t.Error("modified content not found")
	}
}

func TestIntegration_LargeProject(t *testing.T) {
	projectRoot := t.TempDir()
	storageDir := filepath.Join(projectRoot, ".goclaudemem", "indexes", "pageindex")

	// Create 50 files.
	for i := 0; i < 50; i++ {
		name := filepath.Join("pkg", "file"+itoa(i)+".go")
		content := "package pkg\n\nfunc Function" + itoa(i) + "() {\n\t// implementation " + itoa(i) + "\n}\n"
		writeFile(t, projectRoot, name, content)
	}

	pi := New(storageDir, projectRoot, 10*1024*1024, 32*1024)
	if err := pi.Open(); err != nil {
		t.Fatal(err)
	}
	defer pi.store.Close()

	report, err := pi.Build(context.Background(), index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})
	if err != nil {
		t.Fatal(err)
	}
	if report.FilesScanned < 50 {
		t.Errorf("FilesScanned = %d, want >= 50", report.FilesScanned)
	}
	if report.EntriesAdded == 0 {
		t.Error("no entries added")
	}

	// Search across all files.
	result, _ := pi.Query(context.Background(), "implementation", index.QueryOpts{Limit: 20})
	if len(result.Results) == 0 {
		t.Error("no results in large project")
	}
}

func TestIntegration_BinaryFileExclusion(t *testing.T) {
	projectRoot := t.TempDir()
	storageDir := filepath.Join(projectRoot, ".goclaudemem", "indexes", "pageindex")

	// Create a text file and a binary file.
	writeFile(t, projectRoot, "code.go", "package main\nfunc main() {}\n")
	binaryPath := filepath.Join(projectRoot, "image.png")
	os.WriteFile(binaryPath, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}, 0o644)

	pi := New(storageDir, projectRoot, 10*1024*1024, 32*1024)
	if err := pi.Open(); err != nil {
		t.Fatal(err)
	}
	defer pi.store.Close()

	report, _ := pi.Build(context.Background(), index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Binary file should not be indexed.
	result, _ := pi.Query(context.Background(), "PNG", index.QueryOpts{Limit: 10})
	if len(result.Results) > 0 {
		t.Error("binary file content should not be indexed")
	}
	_ = report
}

func TestIntegration_PurgeAndRebuild(t *testing.T) {
	pi, _ := newTestPageIndex(t)
	ctx := context.Background()

	// Build.
	pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})

	// Verify data exists.
	health, _ := pi.Status(ctx)
	if health.EntryCount == 0 {
		t.Fatal("no entries after build")
	}

	// Purge.
	pi.Purge(ctx)

	// Reopen store after purge (purge closes DB and removes dir).
	if err := pi.Open(); err != nil {
		t.Fatal(err)
	}

	// Rebuild.
	report, err := pi.Build(ctx, index.BuildScope{}, index.BuildOpts{Mode: index.BuildFull})
	if err != nil {
		t.Fatal(err)
	}
	if report.EntriesAdded == 0 {
		t.Error("no entries after rebuild")
	}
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
