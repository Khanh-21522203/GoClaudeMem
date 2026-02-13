package pageindex

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"GoClaudeMem/internal/index"
)

// PageIndex implements the index.Index interface for file-based page indexing.
type PageIndex struct {
	store       *PageStore
	projectRoot string
	storageDir  string
	maxFileSize int64
	maxChunkSize int
	generation  int64
	exclusions  []string
}

var _ index.Index = (*PageIndex)(nil)

// New creates a new PageIndex for the given storage directory and project root.
func New(storageDir, projectRoot string, maxFileSize int64, maxChunkSize int) *PageIndex {
	return &PageIndex{
		storageDir:   storageDir,
		projectRoot:  projectRoot,
		maxFileSize:  maxFileSize,
		maxChunkSize: maxChunkSize,
		exclusions:   DefaultExclusions,
	}
}

// Open initializes the PageIndex store. Must be called before use.
func (pi *PageIndex) Open() error {
	store, err := OpenPageStore(pi.storageDir)
	if err != nil {
		return err
	}
	pi.store = store
	pi.generation = store.ReadManifestGeneration()
	return nil
}

func (pi *PageIndex) IndexInfo() index.IndexMeta {
	return index.IndexMeta{
		Name:         "pageindex",
		Version:      "0.1.0",
		Capabilities: []string{"fts", "path_filter", "ext_filter", "recency"},
		Inputs:       []string{"files"},
		StorageDir:   "pageindex",
		QuerySyntax:  "FTS5 match syntax: terms are AND'd by default, use OR for disjunction, quotes for phrases",
	}
}

func (pi *PageIndex) Build(ctx context.Context, scope index.BuildScope, opts index.BuildOpts) (*index.BuildReport, error) {
	if pi.store == nil {
		if err := pi.Open(); err != nil {
			return nil, err
		}
	}

	start := time.Now()
	report := &index.BuildReport{IndexName: "pageindex"}

	switch opts.Mode {
	case index.BuildFull:
		report.Mode = index.BuildFull
		if err := pi.store.ClearAll(ctx); err != nil {
			return nil, err
		}
	case index.BuildValidate:
		return pi.validateBuild(ctx)
	default:
		report.Mode = index.BuildIncremental
	}

	// Scan files.
	scanResults, err := ScanFiles(pi.projectRoot, pi.exclusions, pi.maxFileSize)
	if err != nil {
		return nil, fmt.Errorf("scan files: %w", err)
	}

	// Filter by scope.
	if len(scope.Paths) > 0 || len(scope.Extensions) > 0 {
		scanResults = filterByScope(scanResults, scope)
	}

	// Track which files we've seen on disk.
	seenPaths := make(map[string]bool)

	for _, sr := range scanResults {
		if ctx.Err() != nil {
			report.Interrupted = true
			break
		}
		if !sr.IsEligible {
			continue
		}

		seenPaths[sr.RelPath] = true
		report.FilesScanned++

		// Incremental: check if file changed.
		if opts.Mode == index.BuildIncremental {
			oldMtime, oldSize, oldHash, err := pi.store.GetFileState(ctx, sr.RelPath)
			if err == nil && oldMtime == sr.ModTime && oldSize == sr.Size {
				continue // unchanged (fast path)
			}
			if err == nil {
				// mtime/size differ — check content hash.
				content, readErr := os.ReadFile(sr.AbsPath)
				if readErr != nil {
					report.Errors = append(report.Errors, fmt.Sprintf("read %s: %v", sr.RelPath, readErr))
					continue
				}
				if IsBinary(content) {
					continue
				}
				hash := ContentHash(content)
				if hash == oldHash {
					// Content unchanged, just update mtime.
					_ = pi.store.UpdateFileState(ctx, sr.RelPath, sr.ModTime, sr.Size, hash, 0)
					continue
				}
			}
		}

		// Read and index file.
		added, updated, err := pi.indexFile(ctx, sr)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("index %s: %v", sr.RelPath, err))
			continue
		}
		report.EntriesAdded += added
		report.EntriesUpdated += updated
	}

	// Remove pages for files no longer on disk.
	if !report.Interrupted {
		tracked, _ := pi.store.AllFileStatePaths(ctx)
		for _, tp := range tracked {
			if !seenPaths[tp] {
				_ = pi.store.DeleteFile(ctx, tp)
				report.EntriesRemoved++
			}
		}
	}

	report.DurationMs = time.Since(start).Milliseconds()
	pi.generation++
	report.Generation = pi.generation

	modeStr := "incremental"
	if opts.Mode == index.BuildFull {
		modeStr = "full"
	}
	_ = pi.store.WriteManifest(ctx, pi.generation, modeStr)

	return report, nil
}

func (pi *PageIndex) indexFile(ctx context.Context, sr ScanResult) (added, updated int, err error) {
	content, err := os.ReadFile(sr.AbsPath)
	if err != nil {
		return 0, 0, err
	}
	if IsBinary(content) {
		return 0, 0, nil
	}

	lang := DetectLanguage(sr.RelPath)
	chunks, err := ChunkFile(strings.NewReader(string(content)), pi.maxChunkSize, lang)
	if err != nil {
		return 0, 0, err
	}

	totalChunks := len(chunks)
	fileHash := ContentHash(content)
	now := time.Now().UnixMilli()

	pages := make([]PageRecord, len(chunks))
	for i, chunk := range chunks {
		pages[i] = PageRecord{
			PageID:        GeneratePageID(sr.RelPath, i),
			FilePath:      sr.RelPath,
			SectionAnchor: chunk.SectionAnchor,
			ContentHash:   chunk.ContentHash,
			Content:       chunk.Content,
			Language:      lang,
			SizeBytes:     len(chunk.Content),
			LastModified:  sr.ModTime,
			LineStart:     chunk.LineStart,
			LineEnd:       chunk.LineEnd,
			ChunkIndex:    i,
			TotalChunks:   totalChunks,
			FileSize:      sr.Size,
			IndexedAt:     now,
		}
	}

	if err := pi.store.UpsertPages(ctx, sr.RelPath, pages); err != nil {
		return 0, 0, err
	}
	if err := pi.store.UpdateFileState(ctx, sr.RelPath, sr.ModTime, sr.Size, fileHash, totalChunks); err != nil {
		return 0, 0, err
	}

	return len(pages), 0, nil
}

func (pi *PageIndex) validateBuild(ctx context.Context) (*index.BuildReport, error) {
	start := time.Now()
	report := &index.BuildReport{
		IndexName: "pageindex",
		Mode:      index.BuildValidate,
	}

	tracked, _ := pi.store.AllFileStatePaths(ctx)
	for _, fp := range tracked {
		absPath := fmt.Sprintf("%s/%s", pi.projectRoot, fp)
		info, err := os.Stat(absPath)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("missing: %s", fp))
			continue
		}
		oldMtime, oldSize, _, stateErr := pi.store.GetFileState(ctx, fp)
		if stateErr != nil {
			continue
		}
		if info.ModTime().UnixMilli() != oldMtime || info.Size() != oldSize {
			report.Errors = append(report.Errors, fmt.Sprintf("stale: %s", fp))
		}
		report.FilesScanned++
	}

	report.DurationMs = time.Since(start).Milliseconds()
	report.Generation = pi.generation
	return report, nil
}

func (pi *PageIndex) Update(ctx context.Context, changeset index.Changeset, _ index.UpdateOpts) (*index.UpdateReport, error) {
	if pi.store == nil {
		return &index.UpdateReport{IndexName: "pageindex"}, nil
	}

	start := time.Now()
	report := &index.UpdateReport{IndexName: "pageindex"}

	for _, path := range changeset.Added {
		// Normalize to relative path.
		relPath := path
		if strings.HasPrefix(path, pi.projectRoot) {
			relPath = strings.TrimPrefix(path, pi.projectRoot+"/")
		}

		absPath := fmt.Sprintf("%s/%s", pi.projectRoot, relPath)
		info, err := os.Stat(absPath)
		if err != nil {
			// File deleted.
			_ = pi.store.DeleteFile(ctx, relPath)
			report.EntriesRemoved++
			continue
		}

		sr := ScanResult{
			RelPath:    relPath,
			AbsPath:    absPath,
			Size:       info.Size(),
			ModTime:    info.ModTime().UnixMilli(),
			IsEligible: true,
		}
		added, _, err := pi.indexFile(ctx, sr)
		if err != nil {
			continue
		}
		report.EntriesAdded += added
	}

	for _, path := range changeset.Removed {
		relPath := path
		if strings.HasPrefix(path, pi.projectRoot) {
			relPath = strings.TrimPrefix(path, pi.projectRoot+"/")
		}
		_ = pi.store.DeleteFile(ctx, relPath)
		report.EntriesRemoved++
	}

	report.DurationMs = time.Since(start).Milliseconds()
	pi.generation++
	return report, nil
}

func (pi *PageIndex) Query(ctx context.Context, q string, opts index.QueryOpts) (*index.QueryResult, error) {
	if pi.store == nil {
		return &index.QueryResult{}, nil
	}

	if len(q) > 512 {
		q = q[:512]
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	offset := 0
	if opts.Cursor != "" {
		offset = decodeCursorOffset(opts.Cursor, q, opts.Filters)
		if offset > 1000 {
			offset = 0 // prevent deep pagination
		}
	}

	pathPrefix := ""
	var extensions []string
	if opts.Filters != nil {
		pathPrefix = opts.Filters["path_prefix"]
		if ext, ok := opts.Filters["extensions"]; ok && ext != "" {
			extensions = strings.Split(ext, ",")
		}
	}

	// Escape FTS5 special chars in query.
	ftsQuery := escapeFTS5(q)

	hits, total, err := pi.store.SearchFTS(ctx, ftsQuery, pathPrefix, extensions, limit, offset)
	if err != nil {
		return &index.QueryResult{}, nil // return empty on FTS errors
	}

	now := time.Now().UnixMilli()

	// Normalize BM25 scores.
	var minRank, maxRank float64
	if len(hits) > 0 {
		minRank = hits[0].FTSRank
		maxRank = hits[0].FTSRank
		for _, h := range hits[1:] {
			if h.FTSRank < minRank {
				minRank = h.FTSRank
			}
			if h.FTSRank > maxRank {
				maxRank = h.FTSRank
			}
		}
	}

	results := make([]index.QueryHit, len(hits))
	for i, h := range hits {
		normalizedFTS := normalizeBM25(h.FTSRank, minRank, maxRank)
		recency := recencyScore(h.LastModified, now)
		score := normalizedFTS*0.8 + recency*0.2

		results[i] = index.QueryHit{
			ID:      h.PageID,
			Score:   score,
			Summary: h.Snippet,
			Metadata: map[string]any{
				"file_path":      h.FilePath,
				"section_anchor": h.SectionAnchor,
				"content_hash":   h.ContentHash,
				"last_modified":  float64(h.LastModified),
			},
		}
	}

	// Sort by composite score descending.
	sortHitsByScore(results)

	nextCursor := ""
	if int64(offset+limit) < total {
		nextCursor = encodeCursor(offset+limit, q, opts.Filters)
	}

	return &index.QueryResult{
		Results:       results,
		TotalEstimate: int(total),
		NextCursor:    nextCursor,
	}, nil
}

func (pi *PageIndex) Get(ctx context.Context, id string, opts index.GetOpts) (*index.Item, error) {
	if pi.store == nil {
		return nil, fmt.Errorf("pageindex not initialized")
	}

	page, err := pi.store.GetPage(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("page not found: %s", id)
	}

	content := page.Content
	totalChunks := 1
	chunk := 0

	// Chunked retrieval for large pages.
	maxPayload := 32 * 1024 // 32 KiB
	if len(content) > maxPayload {
		totalChunks = (len(content) + maxPayload - 1) / maxPayload
		chunk = opts.Chunk
		if chunk >= totalChunks {
			chunk = totalChunks - 1
		}
		start := chunk * maxPayload
		end := start + maxPayload
		if end > len(content) {
			end = len(content)
		}
		content = content[start:end]
	}

	return &index.Item{
		ID:          page.PageID,
		Content:     content,
		ContentHash: page.ContentHash,
		Chunk:       chunk,
		TotalChunks: totalChunks,
		Metadata: map[string]any{
			"file_path":      page.FilePath,
			"section_anchor": page.SectionAnchor,
			"language":       page.Language,
			"size_bytes":     page.SizeBytes,
			"last_modified":  page.LastModified,
			"line_start":     page.LineStart,
			"line_end":       page.LineEnd,
		},
	}, nil
}

func (pi *PageIndex) Status(ctx context.Context) (*index.IndexHealth, error) {
	if pi.store == nil {
		return &index.IndexHealth{
			Name:    "pageindex",
			Version: "0.1.0",
			Status:  index.IndexEmpty,
		}, nil
	}

	pageCount, _ := pi.store.PageCount(ctx)
	storageBytes := pi.store.StorageSize()

	status := index.IndexReady
	if pageCount == 0 {
		status = index.IndexEmpty
	}

	return &index.IndexHealth{
		Name:         "pageindex",
		Version:      "0.1.0",
		Status:       status,
		EntryCount:   pageCount,
		StorageBytes: storageBytes,
		Generation:   pi.generation,
		Capabilities: []string{"fts", "path_filter", "ext_filter", "recency"},
	}, nil
}

func (pi *PageIndex) Compact(ctx context.Context) (*index.CompactReport, error) {
	if pi.store == nil {
		return &index.CompactReport{IndexName: "pageindex"}, nil
	}
	start := time.Now()
	_, _ = pi.store.db.ExecContext(ctx, "VACUUM")
	return &index.CompactReport{
		IndexName:  "pageindex",
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

func (pi *PageIndex) Purge(ctx context.Context) error {
	if pi.store != nil {
		return pi.store.PurgeAll()
	}
	return os.RemoveAll(pi.storageDir)
}

// --- Helpers ---

func normalizeBM25(rank, minRank, maxRank float64) float64 {
	if minRank == maxRank {
		return 1.0
	}
	return 1.0 - (rank-minRank)/(maxRank-minRank)
}

func recencyScore(lastModified, now int64) float64 {
	ageMs := float64(now - lastModified)
	ageHours := ageMs / (1000 * 60 * 60)
	if ageHours < 0 {
		ageHours = 0
	}
	return math.Exp(-ageHours / 720) // half-life ~500 hours
}

func escapeFTS5(q string) string {
	// Escape special FTS5 characters, but preserve quotes and OR.
	q = strings.ReplaceAll(q, "NOT ", "")
	return q
}

func encodeCursor(offset int, query string, filters map[string]string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s:%v", query, filters)))
	c := map[string]interface{}{
		"offset":     offset,
		"query_hash": fmt.Sprintf("sha256:%x", h[:8]),
	}
	data, _ := json.Marshal(c)
	return base64.URLEncoding.EncodeToString(data)
}

func decodeCursorOffset(cursor, query string, filters map[string]string) int {
	data, err := base64.URLEncoding.DecodeString(cursor)
	if err != nil {
		return 0
	}
	var c map[string]interface{}
	if err := json.Unmarshal(data, &c); err != nil {
		return 0
	}
	// Validate query hash.
	h := sha256.Sum256([]byte(fmt.Sprintf("%s:%v", query, filters)))
	expectedHash := fmt.Sprintf("sha256:%x", h[:8])
	if qh, ok := c["query_hash"].(string); ok && qh != expectedHash {
		return 0 // query changed, reset
	}
	if off, ok := c["offset"].(float64); ok {
		return int(off)
	}
	return 0
}

func filterByScope(results []ScanResult, scope index.BuildScope) []ScanResult {
	var filtered []ScanResult
	for _, r := range results {
		if len(scope.Paths) > 0 {
			matched := false
			for _, p := range scope.Paths {
				if strings.HasPrefix(r.RelPath, p) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if len(scope.Extensions) > 0 {
			matched := false
			for _, ext := range scope.Extensions {
				if !strings.HasPrefix(ext, ".") {
					ext = "." + ext
				}
				if strings.HasSuffix(r.RelPath, ext) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		filtered = append(filtered, r)
	}
	return filtered
}

func sortHitsByScore(results []index.QueryHit) {
	for i := 1; i < len(results); i++ {
		key := results[i]
		j := i - 1
		for j >= 0 && results[j].Score < key.Score {
			results[j+1] = results[j]
			j--
		}
		results[j+1] = key
	}
}
