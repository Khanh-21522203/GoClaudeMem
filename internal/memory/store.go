package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"GoClaudeMem/internal/storage"

	_ "modernc.org/sqlite"
)

// Store manages the SQLite database for the memory subsystem.
type Store struct {
	db   *sql.DB
	path string
	mu   sync.RWMutex
}

// OpenStore opens or creates the memory SQLite database at the given path
// with WAL mode and runs schema migrations.
func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open memory db: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := storage.ApplyPragmas(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply pragmas: %w", err)
	}

	s := &Store{db: db, path: path}

	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate memory db: %w", err)
	}

	return s, nil
}

// Close closes the database, running a passive WAL checkpoint first.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db == nil {
		return nil
	}
	_ = storage.CheckpointPassive(s.db)
	return s.db.Close()
}

// DB returns the underlying sql.DB for advanced queries.
func (s *Store) DB() *sql.DB { return s.db }

// --- Schema Migrations ---

type migration struct {
	Version int
	Up      func(tx *sql.Tx) error
}

var migrations = []migration{
	{Version: 1, Up: createInitialSchema},
}

func (s *Store) migrate() error {
	// Ensure schema_version table exists.
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (
		version    INTEGER PRIMARY KEY,
		applied_at INTEGER NOT NULL
	)`); err != nil {
		return err
	}

	var current int
	row := s.db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_version")
	if err := row.Scan(&current); err != nil {
		return err
	}

	for _, m := range migrations {
		if m.Version <= current {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if err := m.Up(tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration v%d: %w", m.Version, err)
		}
		if _, err := tx.Exec("INSERT INTO schema_version (version, applied_at) VALUES (?, ?)",
			m.Version, time.Now().UnixMilli()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func createInitialSchema(tx *sql.Tx) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS observations (
			observation_id  TEXT PRIMARY KEY,
			session_id      TEXT NOT NULL,
			timestamp       INTEGER NOT NULL,
			hook_type       TEXT NOT NULL,
			summary         TEXT NOT NULL DEFAULT '',
			detail          TEXT NOT NULL DEFAULT '',
			tags            TEXT NOT NULL DEFAULT '[]',
			redaction_flags TEXT NOT NULL DEFAULT '[]',
			provenance      TEXT NOT NULL DEFAULT '',
			forgotten       INTEGER NOT NULL DEFAULT 0,
			forgotten_at    INTEGER,
			created_at      INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_observations_session ON observations(session_id)`,
		`CREATE INDEX IF NOT EXISTS idx_observations_timestamp ON observations(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_observations_hook_type ON observations(hook_type)`,
		`CREATE INDEX IF NOT EXISTS idx_observations_forgotten ON observations(forgotten)`,

		`CREATE VIRTUAL TABLE IF NOT EXISTS observations_fts USING fts5(
			observation_id UNINDEXED,
			summary,
			detail,
			tags,
			content='observations',
			content_rowid='rowid',
			tokenize='porter unicode61'
		)`,

		`CREATE TRIGGER IF NOT EXISTS observations_ai AFTER INSERT ON observations BEGIN
			INSERT INTO observations_fts(rowid, observation_id, summary, detail, tags)
			VALUES (new.rowid, new.observation_id, new.summary, new.detail, new.tags);
		END`,

		`CREATE TRIGGER IF NOT EXISTS observations_ad AFTER DELETE ON observations BEGIN
			INSERT INTO observations_fts(observations_fts, rowid, observation_id, summary, detail, tags)
			VALUES ('delete', old.rowid, old.observation_id, old.summary, old.detail, old.tags);
		END`,

		`CREATE TRIGGER IF NOT EXISTS observations_au AFTER UPDATE ON observations BEGIN
			INSERT INTO observations_fts(observations_fts, rowid, observation_id, summary, detail, tags)
			VALUES ('delete', old.rowid, old.observation_id, old.summary, old.detail, old.tags);
			INSERT INTO observations_fts(rowid, observation_id, summary, detail, tags)
			VALUES (new.rowid, new.observation_id, new.summary, new.detail, new.tags);
		END`,

		`CREATE TABLE IF NOT EXISTS sessions (
			session_id        TEXT PRIMARY KEY,
			started_at        INTEGER NOT NULL,
			ended_at          INTEGER,
			observation_count INTEGER NOT NULL DEFAULT 0
		)`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt[:60], err)
		}
	}
	return nil
}

// --- CRUD Operations ---

// InsertObservation inserts a single observation.
func (s *Store) InsertObservation(ctx context.Context, obs *Observation) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tagsJSON, _ := json.Marshal(obs.Tags)
	flagsJSON, _ := json.Marshal(obs.RedactionFlags)

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO observations (observation_id, session_id, timestamp, hook_type, summary, detail, tags, redaction_flags, provenance, forgotten, forgotten_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		obs.ObservationID, obs.SessionID, obs.Timestamp, obs.HookType,
		obs.Summary, obs.Detail, string(tagsJSON), string(flagsJSON),
		obs.Provenance, boolToInt(obs.Forgotten), obs.ForgottenAt, obs.CreatedAt,
	)
	return err
}

// InsertBatch inserts multiple observations in a single transaction.
func (s *Store) InsertBatch(ctx context.Context, observations []*Observation) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Use IMMEDIATE to acquire write lock upfront, avoiding deadlocks with concurrent readers.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "ROLLBACK; BEGIN IMMEDIATE"); err != nil {
		// Fallback: if we can't upgrade, just use the existing transaction.
		tx.Rollback()
		tx, err = s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx,
		`INSERT OR IGNORE INTO observations (observation_id, session_id, timestamp, hook_type, summary, detail, tags, redaction_flags, provenance, forgotten, forgotten_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, obs := range observations {
		tagsJSON, _ := json.Marshal(obs.Tags)
		flagsJSON, _ := json.Marshal(obs.RedactionFlags)
		if _, err := stmt.ExecContext(ctx,
			obs.ObservationID, obs.SessionID, obs.Timestamp, obs.HookType,
			obs.Summary, obs.Detail, string(tagsJSON), string(flagsJSON),
			obs.Provenance, boolToInt(obs.Forgotten), obs.ForgottenAt, obs.CreatedAt,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetObservation retrieves a single observation by ID.
func (s *Store) GetObservation(ctx context.Context, id string) (*Observation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRowContext(ctx,
		`SELECT observation_id, session_id, timestamp, hook_type, summary, detail, tags, redaction_flags, provenance, forgotten, forgotten_at, created_at
		 FROM observations WHERE observation_id = ?`, id)
	return scanObservation(row)
}

// ForgetObservation tombstones an observation.
func (s *Store) ForgetObservation(ctx context.Context, id string, forgottenAt int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.ExecContext(ctx,
		`UPDATE observations SET forgotten = 1, forgotten_at = ? WHERE observation_id = ? AND forgotten = 0`,
		forgottenAt, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("observation not found or already forgotten: %s", id)
	}
	return nil
}

// SearchFTS performs an FTS5 search returning ranked results.
func (s *Store) SearchFTS(ctx context.Context, query string, sessionID string, hookTypes []string, fromTs, toTs int64, limit, offset int) ([]*SearchResult, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Build dynamic WHERE clause.
	where := "WHERE observations_fts MATCH ? AND o.forgotten = 0"
	args := []interface{}{query}

	if sessionID != "" {
		where += " AND o.session_id = ?"
		args = append(args, sessionID)
	}
	if len(hookTypes) > 0 {
		where += " AND o.hook_type IN (?" + repeatStr(",?", len(hookTypes)-1) + ")"
		for _, ht := range hookTypes {
			args = append(args, ht)
		}
	}
	if fromTs > 0 {
		where += " AND o.timestamp >= ?"
		args = append(args, fromTs)
	}
	if toTs > 0 {
		where += " AND o.timestamp <= ?"
		args = append(args, toTs)
	}

	// Count estimate.
	var totalEstimate int64
	countQ := fmt.Sprintf(
		`SELECT COUNT(*) FROM observations_fts JOIN observations o ON observations_fts.rowid = o.rowid %s`, where)
	_ = s.db.QueryRowContext(ctx, countQ, args...).Scan(&totalEstimate)

	// Ranked query.
	q := fmt.Sprintf(
		`SELECT o.observation_id, o.session_id, o.timestamp, o.hook_type,
			snippet(observations_fts, 1, '<mark>', '</mark>', '...', 64) AS summary_snippet,
			o.tags, bm25(observations_fts) AS fts_rank
		 FROM observations_fts
		 JOIN observations o ON observations_fts.rowid = o.rowid
		 %s
		 ORDER BY fts_rank
		 LIMIT ? OFFSET ?`, where)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []*SearchResult
	for rows.Next() {
		var r SearchResult
		var tagsJSON string
		if err := rows.Scan(&r.ObservationID, &r.SessionID, &r.Timestamp, &r.HookType,
			&r.Summary, &tagsJSON, &r.FTSRank); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal([]byte(tagsJSON), &r.Tags)
		results = append(results, &r)
	}
	return results, totalEstimate, rows.Err()
}

// Timeline retrieves observations in chronological order within a time window.
func (s *Store) Timeline(ctx context.Context, startTs, endTs int64, sessionID string, limit, offset int) ([]*Observation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	where := "WHERE forgotten = 0 AND timestamp >= ? AND timestamp <= ?"
	args := []interface{}{startTs, endTs}

	if sessionID != "" {
		where += " AND session_id = ?"
		args = append(args, sessionID)
	}

	q := fmt.Sprintf(
		`SELECT observation_id, session_id, timestamp, hook_type, summary, detail, tags, redaction_flags, provenance, forgotten, forgotten_at, created_at
		 FROM observations %s ORDER BY timestamp ASC LIMIT ? OFFSET ?`, where)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var obs []*Observation
	for rows.Next() {
		o, err := scanObservationRows(rows)
		if err != nil {
			return nil, err
		}
		obs = append(obs, o)
	}
	return obs, rows.Err()
}

// Stats returns memory subsystem statistics.
func (s *Store) Stats(ctx context.Context) (*StoreStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := &StoreStats{}

	s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM observations WHERE forgotten = 0").Scan(&stats.ObservationCount)
	s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM observations WHERE forgotten = 1").Scan(&stats.ForgottenCount)
	s.db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT session_id) FROM observations").Scan(&stats.SessionCount)
	s.db.QueryRowContext(ctx, "SELECT COALESCE(MIN(timestamp), 0) FROM observations WHERE forgotten = 0").Scan(&stats.OldestTimestamp)
	s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(timestamp), 0) FROM observations WHERE forgotten = 0").Scan(&stats.NewestTimestamp)

	// DB file size.
	if info, err := os.Stat(s.path); err == nil {
		stats.DBSizeBytes = info.Size()
	}

	return stats, nil
}

// EnforceRetention deletes oldest observations to stay within limits.
func (s *Store) EnforceRetention(ctx context.Context, maxDBSize int64, maxObservations int, ttlDays int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Max observations.
	if maxObservations > 0 {
		var count int
		s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM observations WHERE forgotten = 0").Scan(&count)
		if count > maxObservations {
			excess := count - int(float64(maxObservations)*0.9)
			if excess > 0 {
				s.db.ExecContext(ctx,
					`DELETE FROM observations WHERE forgotten = 0 AND observation_id IN (
						SELECT observation_id FROM observations WHERE forgotten = 0 ORDER BY timestamp ASC LIMIT ?)`, excess)
			}
		}
	}

	// Max DB size.
	if maxDBSize > 0 {
		if info, err := os.Stat(s.path); err == nil && info.Size() > maxDBSize {
			target := int(float64(maxDBSize) * 0.9)
			for {
				if info, err := os.Stat(s.path); err != nil || info.Size() <= int64(target) {
					break
				}
				res, err := s.db.ExecContext(ctx,
					`DELETE FROM observations WHERE forgotten = 0 AND observation_id IN (
						SELECT observation_id FROM observations WHERE forgotten = 0 ORDER BY timestamp ASC LIMIT 100)`)
				if err != nil {
					return err
				}
				n, _ := res.RowsAffected()
				if n == 0 {
					break
				}
			}
		}
	}

	// TTL.
	if ttlDays > 0 {
		cutoff := time.Now().Add(-time.Duration(ttlDays) * 24 * time.Hour).UnixMilli()
		s.db.ExecContext(ctx, "DELETE FROM observations WHERE forgotten = 0 AND timestamp < ?", cutoff)
	}

	return nil
}

// Purge deletes the entire database.
func (s *Store) Purge() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db != nil {
		s.db.Close()
		s.db = nil
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(s.path + suffix)
	}
	return nil
}

// UpsertSession creates or updates a session record.
func (s *Store) UpsertSession(ctx context.Context, sessionID string, startedAt int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (session_id, started_at, observation_count) VALUES (?, ?, 0)
		 ON CONFLICT(session_id) DO UPDATE SET observation_count = observation_count + 1`,
		sessionID, startedAt)
	return err
}

// --- Helper types ---

// Observation is the store-level observation record.
type Observation struct {
	ObservationID  string
	SessionID      string
	Timestamp      int64
	HookType       string
	Summary        string
	Detail         string
	Tags           []string
	RedactionFlags []string
	Provenance     string
	Forgotten      bool
	ForgottenAt    *int64
	CreatedAt      int64
}

// SearchResult is a single FTS5 search hit.
type SearchResult struct {
	ObservationID string
	SessionID     string
	Timestamp     int64
	HookType      string
	Summary       string
	Tags          []string
	FTSRank       float64
}

// StoreStats holds memory subsystem statistics.
type StoreStats struct {
	DBSizeBytes      int64
	ObservationCount int64
	ForgottenCount   int64
	SessionCount     int64
	OldestTimestamp  int64
	NewestTimestamp  int64
}

// --- Helpers ---

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func repeatStr(s string, n int) string {
	result := ""
	for i := 0; i < n; i++ {
		result += s
	}
	return result
}

func scanObservation(row *sql.Row) (*Observation, error) {
	var o Observation
	var tagsJSON, flagsJSON string
	var forgotten int
	var forgottenAt sql.NullInt64
	if err := row.Scan(&o.ObservationID, &o.SessionID, &o.Timestamp, &o.HookType,
		&o.Summary, &o.Detail, &tagsJSON, &flagsJSON, &o.Provenance,
		&forgotten, &forgottenAt, &o.CreatedAt); err != nil {
		return nil, err
	}
	o.Forgotten = forgotten != 0
	if forgottenAt.Valid {
		o.ForgottenAt = &forgottenAt.Int64
	}
	_ = json.Unmarshal([]byte(tagsJSON), &o.Tags)
	_ = json.Unmarshal([]byte(flagsJSON), &o.RedactionFlags)
	return &o, nil
}

func scanObservationRows(rows *sql.Rows) (*Observation, error) {
	var o Observation
	var tagsJSON, flagsJSON string
	var forgotten int
	var forgottenAt sql.NullInt64
	if err := rows.Scan(&o.ObservationID, &o.SessionID, &o.Timestamp, &o.HookType,
		&o.Summary, &o.Detail, &tagsJSON, &flagsJSON, &o.Provenance,
		&forgotten, &forgottenAt, &o.CreatedAt); err != nil {
		return nil, err
	}
	o.Forgotten = forgotten != 0
	if forgottenAt.Valid {
		o.ForgottenAt = &forgottenAt.Int64
	}
	_ = json.Unmarshal([]byte(tagsJSON), &o.Tags)
	_ = json.Unmarshal([]byte(flagsJSON), &o.RedactionFlags)
	return &o, nil
}
