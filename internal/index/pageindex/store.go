package pageindex

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"GoClaudeMem/internal/storage"

	_ "modernc.org/sqlite"
)

// PageStore manages the PageIndex SQLite database.
type PageStore struct {
	db   *sql.DB
	path string
	dir  string
}

// OpenPageStore opens or creates the PageIndex SQLite database.
func OpenPageStore(dir string) (*PageStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	manifestDir := filepath.Join(dir, "manifests")
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		return nil, err
	}
	tmpDir := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(dir, "index.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open pageindex db: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := storage.ApplyPragmas(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply pragmas: %w", err)
	}

	s := &PageStore{db: db, path: dbPath, dir: dir}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *PageStore) Close() error {
	if s.db == nil {
		return nil
	}
	_ = storage.CheckpointPassive(s.db)
	return s.db.Close()
}

func (s *PageStore) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS pages (
			page_id        TEXT PRIMARY KEY,
			file_path      TEXT NOT NULL,
			section_anchor TEXT NOT NULL DEFAULT '',
			content_hash   TEXT NOT NULL,
			content        TEXT NOT NULL,
			language       TEXT NOT NULL DEFAULT '',
			size_bytes     INTEGER NOT NULL,
			last_modified  INTEGER NOT NULL,
			line_start     INTEGER NOT NULL,
			line_end       INTEGER NOT NULL,
			chunk_index    INTEGER NOT NULL,
			total_chunks   INTEGER NOT NULL,
			file_size      INTEGER NOT NULL,
			indexed_at     INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_pages_file_path ON pages(file_path)`,
		`CREATE INDEX IF NOT EXISTS idx_pages_language ON pages(language)`,
		`CREATE INDEX IF NOT EXISTS idx_pages_last_modified ON pages(last_modified)`,

		`CREATE VIRTUAL TABLE IF NOT EXISTS pages_fts USING fts5(
			page_id UNINDEXED,
			file_path,
			section_anchor,
			content,
			content='pages',
			content_rowid='rowid',
			tokenize='porter unicode61'
		)`,

		`CREATE TRIGGER IF NOT EXISTS pages_ai AFTER INSERT ON pages BEGIN
			INSERT INTO pages_fts(rowid, page_id, file_path, section_anchor, content)
			VALUES (new.rowid, new.page_id, new.file_path, new.section_anchor, new.content);
		END`,
		`CREATE TRIGGER IF NOT EXISTS pages_ad AFTER DELETE ON pages BEGIN
			INSERT INTO pages_fts(pages_fts, rowid, page_id, file_path, section_anchor, content)
			VALUES ('delete', old.rowid, old.page_id, old.file_path, old.section_anchor, old.content);
		END`,
		`CREATE TRIGGER IF NOT EXISTS pages_au AFTER UPDATE ON pages BEGIN
			INSERT INTO pages_fts(pages_fts, rowid, page_id, file_path, section_anchor, content)
			VALUES ('delete', old.rowid, old.page_id, old.file_path, old.section_anchor, old.content);
			INSERT INTO pages_fts(rowid, page_id, file_path, section_anchor, content)
			VALUES (new.rowid, new.page_id, new.file_path, new.section_anchor, new.content);
		END`,

		`CREATE TABLE IF NOT EXISTS file_state (
			file_path     TEXT PRIMARY KEY,
			mtime         INTEGER NOT NULL,
			size          INTEGER NOT NULL,
			content_hash  TEXT NOT NULL,
			page_count    INTEGER NOT NULL,
			last_indexed  INTEGER NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("pageindex migrate: %w", err)
		}
	}
	return nil
}

// UpsertPages inserts or replaces pages for a file in a single transaction.
func (s *PageStore) UpsertPages(ctx context.Context, filePath string, pages []PageRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Delete old pages for this file.
	if _, err := tx.ExecContext(ctx, "DELETE FROM pages WHERE file_path = ?", filePath); err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO pages (page_id, file_path, section_anchor, content_hash, content, language, size_bytes, last_modified, line_start, line_end, chunk_index, total_chunks, file_size, indexed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, p := range pages {
		if _, err := stmt.ExecContext(ctx,
			p.PageID, p.FilePath, p.SectionAnchor, p.ContentHash, p.Content,
			p.Language, p.SizeBytes, p.LastModified, p.LineStart, p.LineEnd,
			p.ChunkIndex, p.TotalChunks, p.FileSize, p.IndexedAt,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateFileState updates the change detection state for a file.
func (s *PageStore) UpdateFileState(ctx context.Context, filePath string, mtime, size int64, contentHash string, pageCount int) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO file_state (file_path, mtime, size, content_hash, page_count, last_indexed)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		filePath, mtime, size, contentHash, pageCount, time.Now().UnixMilli())
	return err
}

// GetFileState retrieves change detection state for a file.
func (s *PageStore) GetFileState(ctx context.Context, filePath string) (mtime, size int64, contentHash string, err error) {
	err = s.db.QueryRowContext(ctx,
		"SELECT mtime, size, content_hash FROM file_state WHERE file_path = ?", filePath).
		Scan(&mtime, &size, &contentHash)
	return
}

// DeleteFile removes all pages and file_state for a file.
func (s *PageStore) DeleteFile(ctx context.Context, filePath string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM pages WHERE file_path = ?", filePath); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM file_state WHERE file_path = ?", filePath)
	return err
}

// AllFileStatePaths returns all tracked file paths.
func (s *PageStore) AllFileStatePaths(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT file_path FROM file_state")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// ClearAll deletes all data (for full rebuild).
func (s *PageStore) ClearAll(ctx context.Context) error {
	for _, q := range []string{
		"DELETE FROM pages",
		"DELETE FROM file_state",
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// PageCount returns the total number of pages.
func (s *PageStore) PageCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pages").Scan(&count)
	return count, err
}

// FileCount returns the total number of tracked files.
func (s *PageStore) FileCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM file_state").Scan(&count)
	return count, err
}

// StorageSize returns the database file size.
func (s *PageStore) StorageSize() int64 {
	info, err := os.Stat(s.path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// GetPage retrieves a single page by ID.
func (s *PageStore) GetPage(ctx context.Context, pageID string) (*PageRecord, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT page_id, file_path, section_anchor, content_hash, content, language,
			size_bytes, last_modified, line_start, line_end, chunk_index, total_chunks, file_size, indexed_at
		 FROM pages WHERE page_id = ?`, pageID)
	var p PageRecord
	err := row.Scan(&p.PageID, &p.FilePath, &p.SectionAnchor, &p.ContentHash, &p.Content,
		&p.Language, &p.SizeBytes, &p.LastModified, &p.LineStart, &p.LineEnd,
		&p.ChunkIndex, &p.TotalChunks, &p.FileSize, &p.IndexedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SearchFTS performs FTS5 search on pages.
func (s *PageStore) SearchFTS(ctx context.Context, query, pathPrefix string, extensions []string, limit, offset int) ([]*PageSearchHit, int64, error) {
	where := "WHERE pages_fts MATCH ?"
	args := []interface{}{query}

	if pathPrefix != "" {
		where += " AND p.file_path LIKE ? || '%'"
		args = append(args, pathPrefix)
	}
	if len(extensions) > 0 {
		clauses := make([]string, len(extensions))
		for i, ext := range extensions {
			if !hasPrefix(ext, ".") {
				ext = "." + ext
			}
			clauses[i] = "p.file_path LIKE '%' || ?"
			args = append(args, ext)
		}
		where += " AND (" + joinStr(clauses, " OR ") + ")"
	}

	// Count.
	var total int64
	countQ := fmt.Sprintf("SELECT COUNT(*) FROM pages_fts JOIN pages p ON pages_fts.rowid = p.rowid %s", where)
	_ = s.db.QueryRowContext(ctx, countQ, args...).Scan(&total)

	// Search.
	q := fmt.Sprintf(
		`SELECT p.page_id, p.file_path, p.section_anchor,
			snippet(pages_fts, 3, '<mark>', '</mark>', '...', 64) AS snippet,
			p.content_hash, p.last_modified,
			bm25(pages_fts, 2.0, 1.5, 1.0) AS fts_rank
		 FROM pages_fts
		 JOIN pages p ON pages_fts.rowid = p.rowid
		 %s
		 ORDER BY fts_rank
		 LIMIT ? OFFSET ?`, where)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []*PageSearchHit
	for rows.Next() {
		var h PageSearchHit
		if err := rows.Scan(&h.PageID, &h.FilePath, &h.SectionAnchor,
			&h.Snippet, &h.ContentHash, &h.LastModified, &h.FTSRank); err != nil {
			return nil, 0, err
		}
		results = append(results, &h)
	}
	return results, total, rows.Err()
}

// WriteManifest writes the current manifest to disk.
func (s *PageStore) WriteManifest(ctx context.Context, generation int64, buildMode string) error {
	pageCount, _ := s.PageCount(ctx)
	fileCount, _ := s.FileCount(ctx)

	manifest := map[string]interface{}{
		"index_name":    "pageindex",
		"version":       "0.1.0",
		"generation":    generation,
		"entry_count":   pageCount,
		"file_count":    fileCount,
		"schema_version": 1,
		"build_mode":    buildMode,
		"created_at":    time.Now().UnixMilli(),
		"updated_at":    time.Now().UnixMilli(),
	}

	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}

	// Write generation-specific manifest.
	genPath := filepath.Join(s.dir, "manifests", fmt.Sprintf("manifest_%03d.json", generation))
	if err := os.WriteFile(genPath, data, 0o644); err != nil {
		return err
	}

	// Write current manifest.
	currentPath := filepath.Join(s.dir, "manifests", "manifest.json")
	return os.WriteFile(currentPath, data, 0o644)
}

// ReadManifestGeneration reads the current generation from manifest.
func (s *PageStore) ReadManifestGeneration() int64 {
	path := filepath.Join(s.dir, "manifests", "manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		return 0
	}
	if gen, ok := m["generation"].(float64); ok {
		return int64(gen)
	}
	return 0
}

// PurgeAll removes all data and files.
func (s *PageStore) PurgeAll() error {
	if s.db != nil {
		s.db.Close()
		s.db = nil
	}
	return os.RemoveAll(s.dir)
}

// --- Types ---

// PageRecord is the store-level page record.
type PageRecord struct {
	PageID        string
	FilePath      string
	SectionAnchor string
	ContentHash   string
	Content       string
	Language      string
	SizeBytes     int
	LastModified  int64
	LineStart     int
	LineEnd       int
	ChunkIndex    int
	TotalChunks   int
	FileSize      int64
	IndexedAt     int64
}

// PageSearchHit is a single FTS5 search result.
type PageSearchHit struct {
	PageID        string
	FilePath      string
	SectionAnchor string
	Snippet       string
	ContentHash   string
	LastModified  int64
	FTSRank       float64
}

// GeneratePageID creates a deterministic page ID from file path and chunk index.
func GeneratePageID(filePath string, chunkIndex int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", filePath, chunkIndex)))
	return fmt.Sprintf("%x", h[:8])
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func joinStr(strs []string, sep string) string {
	result := ""
	for i, s := range strs {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}
