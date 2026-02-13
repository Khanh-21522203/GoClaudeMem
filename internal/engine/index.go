package engine

import (
	"context"

	"GoClaudeMem/internal/domain"
)

// IndexListResponse is the internal response for index.list.
type IndexListResponse struct {
	Indexes []domain.IndexInfo `json:"indexes"`
}

// IndexStatusRequest is the internal request for index.status.
type IndexStatusRequest struct {
	IndexName string `json:"index_name"`
}

// IndexStatusResponse is the internal response for index.status.
type IndexStatusResponse struct {
	domain.IndexDetailedStatus
}

// IndexBuildRequest is the internal request for index.build.
type IndexBuildRequest struct {
	IndexName string           `json:"index_name"`
	Mode      domain.BuildMode `json:"mode"`
	Scope     domain.BuildScope `json:"scope"`
}

// IndexBuildResponse is the internal response for index.build.
type IndexBuildResponse struct {
	domain.BuildReport
}

// IndexQueryRequest is the internal request for index.query.
type IndexQueryRequest struct {
	IndexName string            `json:"index_name"`
	Query     string            `json:"query"`
	Limit     int               `json:"limit"`
	Cursor    string            `json:"cursor"`
	Filters   map[string]string `json:"filters"`
}

// IndexQueryResponse is the internal response for index.query.
type IndexQueryResponse struct {
	Results       []domain.QueryResult `json:"results"`
	TotalEstimate int64                `json:"total_estimate"`
	NextCursor    string               `json:"next_cursor"`
}

// IndexGetRequest is the internal request for index.get.
type IndexGetRequest struct {
	IndexName string `json:"index_name"`
	ID        string `json:"id"`
	Chunk     int    `json:"chunk"`
}

// IndexGetResponse is the internal response for index.get.
type IndexGetResponse struct {
	domain.IndexItem
}

// IndexCompactRequest is the internal request for index.compact.
type IndexCompactRequest struct {
	IndexName string `json:"index_name"`
}

// IndexCompactResponse is the internal response for index.compact.
type IndexCompactResponse struct {
	domain.CompactReport
}

// IndexPurgeRequest is the internal request for index.purge.
type IndexPurgeRequest struct {
	IndexName string `json:"index_name"`
}

// IndexPurgeResponse is the internal response for index.purge.
type IndexPurgeResponse struct {
	domain.PurgeReport
}

// IndexEngine defines the core index framework operations.
// The core engine MUST NOT depend on MCP transport types.
type IndexEngine interface {
	List(ctx context.Context) (*IndexListResponse, error)
	Status(ctx context.Context, req IndexStatusRequest) (*IndexStatusResponse, error)
	Build(ctx context.Context, req IndexBuildRequest) (*IndexBuildResponse, error)
	Query(ctx context.Context, req IndexQueryRequest) (*IndexQueryResponse, error)
	Get(ctx context.Context, req IndexGetRequest) (*IndexGetResponse, error)
	Compact(ctx context.Context, req IndexCompactRequest) (*IndexCompactResponse, error)
	Purge(ctx context.Context, req IndexPurgeRequest) (*IndexPurgeResponse, error)
	Close() error
}
