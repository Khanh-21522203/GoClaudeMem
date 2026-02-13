package index

import (
	"context"
)

// IndexMeta describes a registered index type.
type IndexMeta struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Capabilities []string `json:"capabilities"`
	Inputs       []string `json:"inputs"`
	StorageDir   string   `json:"storage_dir"`
	QuerySyntax  string   `json:"query_syntax"`
}

// BuildScope restricts a build to specific paths or extensions.
type BuildScope struct {
	Paths      []string `json:"paths,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
}

// BuildOpts controls how an index build operates.
type BuildOpts struct {
	Mode  BuildMode `json:"mode"`
	Force bool      `json:"force"`
}

// BuildMode controls the type of build.
type BuildMode int

const (
	BuildIncremental BuildMode = iota
	BuildFull
	BuildValidate
)

// BuildReport captures metrics from an index build.
type BuildReport struct {
	IndexName      string   `json:"index_name"`
	Mode           BuildMode `json:"mode"`
	FilesScanned   int      `json:"files_scanned"`
	EntriesAdded   int      `json:"entries_added"`
	EntriesUpdated int      `json:"entries_updated"`
	EntriesRemoved int      `json:"entries_removed"`
	DurationMs     int64    `json:"duration_ms"`
	Errors         []string `json:"errors"`
	Generation     int64    `json:"generation"`
	Interrupted    bool     `json:"interrupted"`
}

// Changeset describes file changes for incremental updates.
type Changeset struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Source  string   `json:"source"`
}

// UpdateOpts controls incremental update behavior.
type UpdateOpts struct{}

// UpdateReport captures metrics from an incremental update.
type UpdateReport struct {
	IndexName      string `json:"index_name"`
	EntriesAdded   int    `json:"entries_added"`
	EntriesUpdated int    `json:"entries_updated"`
	EntriesRemoved int    `json:"entries_removed"`
	DurationMs     int64  `json:"duration_ms"`
}

// QueryOpts controls query behavior.
type QueryOpts struct {
	Limit   int               `json:"limit"`
	Cursor  string            `json:"cursor"`
	Filters map[string]string `json:"filters"`
}

// QueryResult is a paginated query response.
type QueryResult struct {
	Results       []QueryHit `json:"results"`
	TotalEstimate int        `json:"total_estimate"`
	NextCursor    string     `json:"next_cursor"`
}

// QueryHit is a single query result.
type QueryHit struct {
	ID       string         `json:"id"`
	Score    float64        `json:"score"`
	Summary  string         `json:"summary"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// GetOpts controls item retrieval.
type GetOpts struct {
	Chunk int `json:"chunk"`
}

// Item is a full item retrieved from an index.
type Item struct {
	ID          string         `json:"id"`
	Content     string         `json:"content"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	Chunk       int            `json:"chunk"`
	TotalChunks int            `json:"total_chunks"`
	ContentHash string         `json:"content_hash"`
}

// IndexStatus represents the current state of an index.
type IndexStatus int

const (
	IndexEmpty IndexStatus = iota
	IndexBuilding
	IndexReady
	IndexStale
	IndexError
)

// String returns the string representation of IndexStatus.
func (s IndexStatus) String() string {
	switch s {
	case IndexEmpty:
		return "empty"
	case IndexBuilding:
		return "building"
	case IndexReady:
		return "ready"
	case IndexStale:
		return "stale"
	case IndexError:
		return "error"
	default:
		return "unknown"
	}
}

// IndexHealth reports health and statistics for an index.
type IndexHealth struct {
	Name             string       `json:"name"`
	Version          string       `json:"version"`
	Status           IndexStatus  `json:"status"`
	EntryCount       int          `json:"entry_count"`
	StorageBytes     int64        `json:"storage_bytes"`
	LastBuild        int64        `json:"last_build"`
	Generation       int64        `json:"generation"`
	ManifestChecksum string       `json:"manifest_checksum"`
	ErrorMessage     string       `json:"error_message"`
	Capabilities     []string     `json:"capabilities"`
	BuildStats       *BuildReport `json:"build_stats,omitempty"`
}

// CompactReport captures metrics from compaction.
type CompactReport struct {
	IndexName        string `json:"index_name"`
	SpaceReclaimed   int64  `json:"space_reclaimed"`
	DurationMs       int64  `json:"duration_ms"`
	EntriesCompacted int    `json:"entries_compacted"`
}

// Index is the interface every index type must implement.
type Index interface {
	IndexInfo() IndexMeta
	Build(ctx context.Context, scope BuildScope, opts BuildOpts) (*BuildReport, error)
	Update(ctx context.Context, changeset Changeset, opts UpdateOpts) (*UpdateReport, error)
	Query(ctx context.Context, q string, opts QueryOpts) (*QueryResult, error)
	Get(ctx context.Context, id string, opts GetOpts) (*Item, error)
	Status(ctx context.Context) (*IndexHealth, error)
	Compact(ctx context.Context) (*CompactReport, error)
	Purge(ctx context.Context) error
}

// Migratable is an optional interface for indexes that support in-place migration.
type Migratable interface {
	CanMigrate(oldVersion string) bool
	Migrate(ctx context.Context, oldVersion string) error
}
