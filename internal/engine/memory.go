package engine

import (
	"context"

	"GoClaudeMem/internal/domain"
)

// MemorySearchRequest is the internal request for memory.search.
type MemorySearchRequest struct {
	Query     string            `json:"query"`
	Limit     int               `json:"limit"`
	Cursor    string            `json:"cursor"`
	SessionID string            `json:"session_id"`
	FromTs    int64             `json:"from_ts"`
	ToTs      int64             `json:"to_ts"`
	HookTypes []domain.HookType `json:"hook_types"`
}

// MemorySearchResponse is the internal response for memory.search.
type MemorySearchResponse struct {
	Results       []MemorySearchResult `json:"results"`
	TotalEstimate int64                `json:"total_estimate"`
	NextCursor    string               `json:"next_cursor"`
}

// MemorySearchResult is a single search hit.
type MemorySearchResult struct {
	ObservationID string        `json:"observation_id"`
	SessionID     string        `json:"session_id"`
	Timestamp     int64         `json:"timestamp"`
	HookType      domain.HookType `json:"hook_type"`
	Summary       string        `json:"summary"`
	Tags          []string      `json:"tags"`
	Score         float64       `json:"score"`
}

// MemoryTimelineRequest is the internal request for memory.timeline.
type MemoryTimelineRequest struct {
	AnchorIDs []string `json:"anchor_ids"`
	Window    string   `json:"window"`
	Limit     int      `json:"limit"`
	Cursor    string   `json:"cursor"`
	SessionID string   `json:"session_id"`
}

// MemoryTimelineResponse is the internal response for memory.timeline.
type MemoryTimelineResponse struct {
	Observations []MemoryTimelineEntry `json:"observations"`
	WindowStart  int64                 `json:"window_start"`
	WindowEnd    int64                 `json:"window_end"`
	NextCursor   string                `json:"next_cursor"`
}

// MemoryTimelineEntry is a single observation in a timeline.
type MemoryTimelineEntry struct {
	ObservationID string        `json:"observation_id"`
	SessionID     string        `json:"session_id"`
	Timestamp     int64         `json:"timestamp"`
	HookType      domain.HookType `json:"hook_type"`
	Summary       string        `json:"summary"`
	Tags          []string      `json:"tags"`
	Provenance    string        `json:"provenance"`
}

// MemoryGetRequest is the internal request for memory.get.
type MemoryGetRequest struct {
	ObservationID string `json:"observation_id"`
}

// MemoryGetResponse is the internal response for memory.get.
type MemoryGetResponse struct {
	domain.Observation
}

// MemoryForgetRequest is the internal request for memory.forget.
type MemoryForgetRequest struct {
	ObservationID string `json:"observation_id"`
}

// MemoryForgetResponse is the internal response for memory.forget.
type MemoryForgetResponse struct {
	ObservationID string `json:"observation_id"`
	ForgottenAt   int64  `json:"forgotten_at"`
}

// MemoryStatusResponse is the internal response for memory.status.
type MemoryStatusResponse struct {
	DBSizeBytes      int64            `json:"db_size_bytes"`
	ObservationCount int64            `json:"observation_count"`
	ForgottenCount   int64            `json:"forgotten_count"`
	SessionCount     int64            `json:"session_count"`
	OldestTimestamp  int64            `json:"oldest_timestamp"`
	NewestTimestamp  int64            `json:"newest_timestamp"`
	FTSStatus        domain.FTSStatus `json:"fts_status"`
	QueueDepth       int64            `json:"queue_depth"`
	EventsDropped    int64            `json:"events_dropped"`
	MaxDBSizeBytes   int64            `json:"max_db_size_bytes"`
	DBUsagePercent   float64          `json:"db_usage_percent"`
}

// MemoryEngine defines the core memory subsystem operations.
// The core engine MUST NOT depend on MCP transport types.
type MemoryEngine interface {
	Search(ctx context.Context, req MemorySearchRequest) (*MemorySearchResponse, error)
	Timeline(ctx context.Context, req MemoryTimelineRequest) (*MemoryTimelineResponse, error)
	Get(ctx context.Context, req MemoryGetRequest) (*MemoryGetResponse, error)
	Forget(ctx context.Context, req MemoryForgetRequest) (*MemoryForgetResponse, error)
	Status(ctx context.Context) (*MemoryStatusResponse, error)
	HandleHook(ctx context.Context, event domain.HookEvent) error
	Purge(ctx context.Context) error
	Close() error
}
