package engine

import (
	"context"

	"GoClaudeMem/internal/domain"
)

// CoreMemoryAdapter wraps CoreEngine to implement the MemoryEngine interface,
// delegating to the core engine's memory methods.
type CoreMemoryAdapter struct {
	core *CoreEngine
}

var _ MemoryEngine = (*CoreMemoryAdapter)(nil)

func NewCoreMemoryAdapter(core *CoreEngine) *CoreMemoryAdapter {
	return &CoreMemoryAdapter{core: core}
}

func (a *CoreMemoryAdapter) Search(ctx context.Context, req MemorySearchRequest) (*MemorySearchResponse, error) {
	return a.core.MemorySearch(ctx, req)
}

func (a *CoreMemoryAdapter) Timeline(ctx context.Context, req MemoryTimelineRequest) (*MemoryTimelineResponse, error) {
	return a.core.MemoryTimeline(ctx, req)
}

func (a *CoreMemoryAdapter) Get(ctx context.Context, req MemoryGetRequest) (*MemoryGetResponse, error) {
	return a.core.MemoryGet(ctx, req)
}

func (a *CoreMemoryAdapter) Forget(ctx context.Context, req MemoryForgetRequest) (*MemoryForgetResponse, error) {
	return a.core.MemoryForget(ctx, req)
}

func (a *CoreMemoryAdapter) Status(ctx context.Context) (*MemoryStatusResponse, error) {
	return a.core.MemoryStatus(ctx)
}

func (a *CoreMemoryAdapter) HandleHook(ctx context.Context, event domain.HookEvent) error {
	return a.core.IngestEvent(ctx, event)
}

func (a *CoreMemoryAdapter) Purge(ctx context.Context) error {
	return a.core.MemoryPurge(ctx)
}

func (a *CoreMemoryAdapter) Close() error {
	return nil // Lifecycle managed by CoreEngine.Shutdown
}

// CoreIndexAdapter wraps CoreEngine to implement the IndexEngine interface.
type CoreIndexAdapter struct {
	core *CoreEngine
}

var _ IndexEngine = (*CoreIndexAdapter)(nil)

func NewCoreIndexAdapter(core *CoreEngine) *CoreIndexAdapter {
	return &CoreIndexAdapter{core: core}
}

func (a *CoreIndexAdapter) List(ctx context.Context) (*IndexListResponse, error) {
	return a.core.IndexList(ctx)
}

func (a *CoreIndexAdapter) Status(ctx context.Context, req IndexStatusRequest) (*IndexStatusResponse, error) {
	return a.core.IndexStatus(ctx, req)
}

func (a *CoreIndexAdapter) Build(ctx context.Context, req IndexBuildRequest) (*IndexBuildResponse, error) {
	return a.core.IndexBuild(ctx, req)
}

func (a *CoreIndexAdapter) Query(ctx context.Context, req IndexQueryRequest) (*IndexQueryResponse, error) {
	return a.core.IndexQuery(ctx, req)
}

func (a *CoreIndexAdapter) Get(ctx context.Context, req IndexGetRequest) (*IndexGetResponse, error) {
	return a.core.IndexGet(ctx, req)
}

func (a *CoreIndexAdapter) Compact(ctx context.Context, req IndexCompactRequest) (*IndexCompactResponse, error) {
	return a.core.IndexCompact(ctx, req)
}

func (a *CoreIndexAdapter) Purge(ctx context.Context, req IndexPurgeRequest) (*IndexPurgeResponse, error) {
	return a.core.IndexPurge(ctx, req)
}

func (a *CoreIndexAdapter) Close() error {
	return nil // Lifecycle managed by CoreEngine.Shutdown
}

// CorePageIndexAdapter wraps CoreEngine to implement the PageIndexEngine interface.
// Delegates to the index framework with index_name = "pageindex".
type CorePageIndexAdapter struct {
	core *CoreEngine
}

var _ PageIndexEngine = (*CorePageIndexAdapter)(nil)

func NewCorePageIndexAdapter(core *CoreEngine) *CorePageIndexAdapter {
	return &CorePageIndexAdapter{core: core}
}

func (a *CorePageIndexAdapter) Build(ctx context.Context, req PageIndexBuildRequest) (*PageIndexBuildResponse, error) {
	resp, err := a.core.IndexBuild(ctx, IndexBuildRequest{
		IndexName: "pageindex",
		Mode:      req.Mode,
	})
	if err != nil {
		return nil, err
	}
	return &PageIndexBuildResponse{BuildReport: resp.BuildReport}, nil
}

func (a *CorePageIndexAdapter) Search(ctx context.Context, req PageIndexSearchRequest) (*PageIndexSearchResponse, error) {
	filters := make(map[string]string)
	if req.PathPrefix != "" {
		filters["path_prefix"] = req.PathPrefix
	}
	if len(req.Extensions) > 0 {
		// Serialize extensions as comma-separated for the filter.
		ext := ""
		for i, e := range req.Extensions {
			if i > 0 {
				ext += ","
			}
			ext += e
		}
		filters["extensions"] = ext
	}

	resp, err := a.core.IndexQuery(ctx, IndexQueryRequest{
		IndexName: "pageindex",
		Query:     req.Query,
		Limit:     req.Limit,
		Cursor:    req.Cursor,
		Filters:   filters,
	})
	if err != nil {
		return nil, err
	}

	results := make([]domain.PageSearchResult, len(resp.Results))
	for i, r := range resp.Results {
		results[i] = domain.PageSearchResult{
			PageID:  r.ID,
			Snippet: r.Summary,
			Score:   r.Score,
		}
		if r.Metadata != nil {
			if fp, ok := r.Metadata["file_path"].(string); ok {
				results[i].FilePath = fp
			}
			if sa, ok := r.Metadata["section_anchor"].(string); ok {
				results[i].SectionAnchor = sa
			}
			if ch, ok := r.Metadata["content_hash"].(string); ok {
				results[i].ContentHash = ch
			}
			if lm, ok := r.Metadata["last_modified"].(float64); ok {
				results[i].LastModified = int64(lm)
			}
		}
	}

	return &PageIndexSearchResponse{
		Results:       results,
		TotalEstimate: resp.TotalEstimate,
		NextCursor:    resp.NextCursor,
	}, nil
}

func (a *CorePageIndexAdapter) GetPage(ctx context.Context, req PageIndexGetPageRequest) (*PageIndexGetPageResponse, error) {
	resp, err := a.core.IndexGet(ctx, IndexGetRequest{
		IndexName: "pageindex",
		ID:        req.PageID,
		Chunk:     req.Chunk,
	})
	if err != nil {
		return nil, err
	}

	page := domain.Page{
		PageID:      resp.ID,
		Content:     resp.Content,
		ContentHash: resp.ContentHash,
		Chunk:       resp.Chunk,
		TotalChunks: resp.TotalChunks,
	}
	if resp.Metadata != nil {
		if fp, ok := resp.Metadata["file_path"].(string); ok {
			page.FilePath = fp
		}
		if sa, ok := resp.Metadata["section_anchor"].(string); ok {
			page.SectionAnchor = sa
		}
	}

	return &PageIndexGetPageResponse{Page: page}, nil
}

func (a *CorePageIndexAdapter) Status(ctx context.Context) (*PageIndexStatusResponse, error) {
	resp, err := a.core.IndexStatus(ctx, IndexStatusRequest{IndexName: "pageindex"})
	if err != nil {
		return nil, err
	}
	return &PageIndexStatusResponse{IndexDetailedStatus: resp.IndexDetailedStatus}, nil
}
