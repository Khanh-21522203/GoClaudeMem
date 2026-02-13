package engine

import (
	"context"

	"GoClaudeMem/internal/domain"
)

// PageIndexBuildRequest is the internal request for pageindex.build.
type PageIndexBuildRequest struct {
	Mode domain.BuildMode `json:"mode"`
}

// PageIndexBuildResponse is the internal response for pageindex.build.
type PageIndexBuildResponse struct {
	domain.BuildReport
}

// PageIndexSearchRequest is the internal request for pageindex.search.
type PageIndexSearchRequest struct {
	Query      string   `json:"query"`
	Limit      int      `json:"limit"`
	Cursor     string   `json:"cursor"`
	PathPrefix string   `json:"path_prefix"`
	Extensions []string `json:"extensions"`
}

// PageIndexSearchResponse is the internal response for pageindex.search.
type PageIndexSearchResponse struct {
	Results       []domain.PageSearchResult `json:"results"`
	TotalEstimate int64                     `json:"total_estimate"`
	NextCursor    string                    `json:"next_cursor"`
}

// PageIndexGetPageRequest is the internal request for pageindex.getPage.
type PageIndexGetPageRequest struct {
	PageID string `json:"page_id"`
	Chunk  int    `json:"chunk"`
}

// PageIndexGetPageResponse is the internal response for pageindex.getPage.
type PageIndexGetPageResponse struct {
	domain.Page
}

// PageIndexStatusResponse is the internal response for pageindex.status.
type PageIndexStatusResponse struct {
	domain.IndexDetailedStatus
}

// PageIndexEngine defines the PageIndex convenience operations.
// Internally delegates to the IndexEngine with index_name = "pageindex".
type PageIndexEngine interface {
	Build(ctx context.Context, req PageIndexBuildRequest) (*PageIndexBuildResponse, error)
	Search(ctx context.Context, req PageIndexSearchRequest) (*PageIndexSearchResponse, error)
	GetPage(ctx context.Context, req PageIndexGetPageRequest) (*PageIndexGetPageResponse, error)
	Status(ctx context.Context) (*PageIndexStatusResponse, error)
}
