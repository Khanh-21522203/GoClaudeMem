package domain

// IndexStatus represents the current state of an index.
type IndexStatus string

const (
	IndexStatusEmpty    IndexStatus = "empty"
	IndexStatusBuilding IndexStatus = "building"
	IndexStatusReady    IndexStatus = "ready"
	IndexStatusStale    IndexStatus = "stale"
	IndexStatusError    IndexStatus = "error"
)

// FTSStatus represents the health of the FTS5 index.
type FTSStatus string

const (
	FTSHealthy  FTSStatus = "healthy"
	FTSDegraded FTSStatus = "degraded"
	FTSMissing  FTSStatus = "missing"
)

// BuildMode controls how an index build operates.
type BuildMode string

const (
	BuildModeFull        BuildMode = "full"
	BuildModeIncremental BuildMode = "incremental"
	BuildModeValidate    BuildMode = "validate"
)

// IndexInfo describes a registered index type.
type IndexInfo struct {
	Name         string      `json:"name"`
	Version      string      `json:"version"`
	Status       IndexStatus `json:"status"`
	EntryCount   int64       `json:"entry_count"`
	StorageBytes int64       `json:"storage_bytes"`
	LastBuild    int64       `json:"last_build"`
	Capabilities []string    `json:"capabilities"`
}

// IndexDetailedStatus extends IndexInfo with build statistics.
type IndexDetailedStatus struct {
	IndexInfo
	Generation       int64      `json:"generation"`
	ManifestChecksum string     `json:"manifest_checksum"`
	ErrorMessage     string     `json:"error_message,omitempty"`
	BuildStats       BuildStats `json:"build_stats"`
}

// BuildStats captures metrics from an index build.
type BuildStats struct {
	FilesScanned   int64 `json:"files_scanned"`
	EntriesAdded   int64 `json:"entries_added"`
	EntriesUpdated int64 `json:"entries_updated"`
	EntriesRemoved int64 `json:"entries_removed"`
	DurationMs     int64 `json:"duration_ms"`
	Errors         int64 `json:"errors"`
}

// BuildScope restricts a build to specific paths or extensions.
type BuildScope struct {
	Paths      []string `json:"paths,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
}

// BuildReport is returned after a build completes.
type BuildReport struct {
	IndexName      string   `json:"index_name"`
	Mode           string   `json:"mode"`
	FilesScanned   int64    `json:"files_scanned"`
	EntriesAdded   int64    `json:"entries_added"`
	EntriesUpdated int64    `json:"entries_updated"`
	EntriesRemoved int64    `json:"entries_removed"`
	DurationMs     int64    `json:"duration_ms"`
	Errors         []string `json:"errors"`
	Generation     int64    `json:"generation"`
	Interrupted    bool     `json:"interrupted"`
}

// CompactReport is returned after compaction completes.
type CompactReport struct {
	IndexName        string `json:"index_name"`
	SpaceReclaimed   int64  `json:"space_reclaimed"`
	DurationMs       int64  `json:"duration_ms"`
	EntriesCompacted int64  `json:"entries_compacted"`
}

// PurgeReport is returned after an index purge.
type PurgeReport struct {
	IndexName  string `json:"index_name"`
	BytesFreed int64  `json:"bytes_freed"`
	PurgedAt   int64  `json:"purged_at"`
}

// QueryResult is a single result from an index query.
type QueryResult struct {
	ID       string                 `json:"id"`
	Score    float64                `json:"score"`
	Summary  string                 `json:"summary"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// IndexItem is a full item retrieved from an index.
type IndexItem struct {
	ID          string                 `json:"id"`
	Content     string                 `json:"content"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
	Chunk       int                    `json:"chunk"`
	TotalChunks int                    `json:"total_chunks"`
	ContentHash string                 `json:"content_hash"`
}
