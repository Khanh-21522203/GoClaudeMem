package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/engine"
)

// MaxPayload64KiB is the default max response payload size.
const MaxPayload64KiB = 64 * 1024

// MaxPayload32KiB is the max response payload for single-item retrievals.
const MaxPayload32KiB = 32 * 1024

// Adapter translates between MCP JSON-RPC requests and internal engine types.
// The core engine never imports this package.
type Adapter struct {
	memory    engine.MemoryEngine
	index     engine.IndexEngine
	pageIndex engine.PageIndexEngine
}

// NewAdapter creates an MCP adapter backed by the given engines.
func NewAdapter(memory engine.MemoryEngine, index engine.IndexEngine, pageIndex engine.PageIndexEngine) *Adapter {
	return &Adapter{
		memory:    memory,
		index:     index,
		pageIndex: pageIndex,
	}
}

// Dispatch routes a tool call to the appropriate engine method.
// It unmarshals the JSON params, calls the engine, marshals the response,
// and enforces payload size limits.
func (a *Adapter) Dispatch(ctx context.Context, toolName string, params json.RawMessage) (json.RawMessage, error) {
	switch toolName {
	// Memory tools
	case "memory.search":
		return dispatch(ctx, params, a.handleMemorySearch, MaxPayload64KiB)
	case "memory.timeline":
		return dispatch(ctx, params, a.handleMemoryTimeline, MaxPayload64KiB)
	case "memory.get":
		return dispatch(ctx, params, a.handleMemoryGet, MaxPayload32KiB)
	case "memory.forget":
		return dispatch(ctx, params, a.handleMemoryForget, MaxPayload64KiB)
	case "memory.status":
		return dispatch(ctx, params, a.handleMemoryStatus, MaxPayload64KiB)

	// Index framework tools
	case "index.list":
		return dispatch(ctx, params, a.handleIndexList, MaxPayload64KiB)
	case "index.status":
		return dispatch(ctx, params, a.handleIndexStatus, MaxPayload64KiB)
	case "index.build":
		return dispatch(ctx, params, a.handleIndexBuild, MaxPayload64KiB)
	case "index.query":
		return dispatch(ctx, params, a.handleIndexQuery, MaxPayload64KiB)
	case "index.get":
		return dispatch(ctx, params, a.handleIndexGet, MaxPayload32KiB)
	case "index.compact":
		return dispatch(ctx, params, a.handleIndexCompact, MaxPayload64KiB)
	case "index.purge":
		return dispatch(ctx, params, a.handleIndexPurge, MaxPayload64KiB)

	// PageIndex tools
	case "pageindex.build":
		return dispatch(ctx, params, a.handlePageIndexBuild, MaxPayload64KiB)
	case "pageindex.search":
		return dispatch(ctx, params, a.handlePageIndexSearch, MaxPayload64KiB)
	case "pageindex.getPage":
		return dispatch(ctx, params, a.handlePageIndexGetPage, MaxPayload32KiB)
	case "pageindex.status":
		return dispatch(ctx, params, a.handlePageIndexStatus, MaxPayload64KiB)

	default:
		return nil, domain.NewError(domain.CodeMethodNotFound, fmt.Sprintf("unknown tool: %s", toolName))
	}
}

// dispatch is a generic helper that unmarshals params, calls the handler, marshals
// the result, and enforces payload size.
func dispatch[P any, R any](
	ctx context.Context,
	rawParams json.RawMessage,
	handler func(context.Context, P) (R, error),
	maxPayload int,
) (json.RawMessage, error) {
	var params P
	if len(rawParams) > 0 {
		if err := json.Unmarshal(rawParams, &params); err != nil {
			return nil, domain.ErrInvalidParams(fmt.Sprintf("invalid params: %v", err))
		}
	}

	result, err := handler(ctx, params)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(result)
	if err != nil {
		return nil, domain.ErrInternal(fmt.Sprintf("failed to marshal response: %v", err))
	}

	if len(data) > maxPayload {
		return nil, domain.ErrPayloadTooLarge()
	}

	return data, nil
}

// --- Memory tool handlers ---

func (a *Adapter) handleMemorySearch(ctx context.Context, params memorySearchParams) (*engine.MemorySearchResponse, error) {
	if params.Query == "" {
		return nil, domain.ErrInvalidParams("query is required")
	}
	if len(params.Query) > 512 {
		return nil, domain.ErrInvalidParams("query exceeds max length of 512 characters")
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	hookTypes := make([]domain.HookType, len(params.HookTypes))
	for i, ht := range params.HookTypes {
		hookTypes[i] = domain.HookType(ht)
	}
	return a.memory.Search(ctx, engine.MemorySearchRequest{
		Query:     params.Query,
		Limit:     limit,
		Cursor:    params.Cursor,
		SessionID: params.SessionID,
		FromTs:    params.FromTs,
		ToTs:      params.ToTs,
		HookTypes: hookTypes,
	})
}

func (a *Adapter) handleMemoryTimeline(ctx context.Context, params memoryTimelineParams) (*engine.MemoryTimelineResponse, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	window := params.Window
	if window == "" {
		window = "1h"
	}
	return a.memory.Timeline(ctx, engine.MemoryTimelineRequest{
		AnchorIDs: params.AnchorIDs,
		Window:    window,
		Limit:     limit,
		Cursor:    params.Cursor,
		SessionID: params.SessionID,
	})
}

func (a *Adapter) handleMemoryGet(ctx context.Context, params memoryGetParams) (*engine.MemoryGetResponse, error) {
	if params.ObservationID == "" {
		return nil, domain.ErrInvalidParams("observation_id is required")
	}
	return a.memory.Get(ctx, engine.MemoryGetRequest{
		ObservationID: params.ObservationID,
	})
}

func (a *Adapter) handleMemoryForget(ctx context.Context, params memoryForgetParams) (*engine.MemoryForgetResponse, error) {
	if params.ObservationID == "" {
		return nil, domain.ErrInvalidParams("observation_id is required")
	}
	return a.memory.Forget(ctx, engine.MemoryForgetRequest{
		ObservationID: params.ObservationID,
	})
}

func (a *Adapter) handleMemoryStatus(ctx context.Context, _ emptyParams) (*engine.MemoryStatusResponse, error) {
	return a.memory.Status(ctx)
}

// --- Index framework tool handlers ---

func (a *Adapter) handleIndexList(ctx context.Context, _ emptyParams) (*engine.IndexListResponse, error) {
	return a.index.List(ctx)
}

func (a *Adapter) handleIndexStatus(ctx context.Context, params indexStatusParams) (*engine.IndexStatusResponse, error) {
	if params.IndexName == "" {
		return nil, domain.ErrInvalidParams("index_name is required")
	}
	return a.index.Status(ctx, engine.IndexStatusRequest{
		IndexName: params.IndexName,
	})
}

func (a *Adapter) handleIndexBuild(ctx context.Context, params indexBuildParams) (*engine.IndexBuildResponse, error) {
	if params.IndexName == "" {
		return nil, domain.ErrInvalidParams("index_name is required")
	}
	mode := domain.BuildMode(params.Mode)
	if mode == "" {
		mode = domain.BuildModeIncremental
	}
	return a.index.Build(ctx, engine.IndexBuildRequest{
		IndexName: params.IndexName,
		Mode:      mode,
		Scope:     domain.BuildScope{Paths: params.Scope.Paths, Extensions: params.Scope.Extensions},
	})
}

func (a *Adapter) handleIndexQuery(ctx context.Context, params indexQueryParams) (*engine.IndexQueryResponse, error) {
	if params.IndexName == "" {
		return nil, domain.ErrInvalidParams("index_name is required")
	}
	if params.Query == "" {
		return nil, domain.ErrInvalidParams("query is required")
	}
	if len(params.Query) > 512 {
		return nil, domain.ErrInvalidParams("query exceeds max length of 512 characters")
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	return a.index.Query(ctx, engine.IndexQueryRequest{
		IndexName: params.IndexName,
		Query:     params.Query,
		Limit:     limit,
		Cursor:    params.Cursor,
		Filters:   params.Filters,
	})
}

func (a *Adapter) handleIndexGet(ctx context.Context, params indexGetParams) (*engine.IndexGetResponse, error) {
	if params.IndexName == "" {
		return nil, domain.ErrInvalidParams("index_name is required")
	}
	if params.ID == "" {
		return nil, domain.ErrInvalidParams("id is required")
	}
	return a.index.Get(ctx, engine.IndexGetRequest{
		IndexName: params.IndexName,
		ID:        params.ID,
		Chunk:     params.Chunk,
	})
}

func (a *Adapter) handleIndexCompact(ctx context.Context, params indexCompactParams) (*engine.IndexCompactResponse, error) {
	if params.IndexName == "" {
		return nil, domain.ErrInvalidParams("index_name is required")
	}
	return a.index.Compact(ctx, engine.IndexCompactRequest{
		IndexName: params.IndexName,
	})
}

func (a *Adapter) handleIndexPurge(ctx context.Context, params indexPurgeParams) (*engine.IndexPurgeResponse, error) {
	if params.IndexName == "" {
		return nil, domain.ErrInvalidParams("index_name is required")
	}
	return a.index.Purge(ctx, engine.IndexPurgeRequest{
		IndexName: params.IndexName,
	})
}

// --- PageIndex tool handlers ---

func (a *Adapter) handlePageIndexBuild(ctx context.Context, params pageIndexBuildParams) (*engine.PageIndexBuildResponse, error) {
	mode := domain.BuildMode(params.Mode)
	if mode == "" {
		mode = domain.BuildModeIncremental
	}
	return a.pageIndex.Build(ctx, engine.PageIndexBuildRequest{
		Mode: mode,
	})
}

func (a *Adapter) handlePageIndexSearch(ctx context.Context, params pageIndexSearchParams) (*engine.PageIndexSearchResponse, error) {
	if params.Query == "" {
		return nil, domain.ErrInvalidParams("query is required")
	}
	if len(params.Query) > 512 {
		return nil, domain.ErrInvalidParams("query exceeds max length of 512 characters")
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	return a.pageIndex.Search(ctx, engine.PageIndexSearchRequest{
		Query:      params.Query,
		Limit:      limit,
		Cursor:     params.Cursor,
		PathPrefix: params.PathPrefix,
		Extensions: params.Extensions,
	})
}

func (a *Adapter) handlePageIndexGetPage(ctx context.Context, params pageIndexGetPageParams) (*engine.PageIndexGetPageResponse, error) {
	if params.PageID == "" {
		return nil, domain.ErrInvalidParams("page_id is required")
	}
	return a.pageIndex.GetPage(ctx, engine.PageIndexGetPageRequest{
		PageID: params.PageID,
		Chunk:  params.Chunk,
	})
}

func (a *Adapter) handlePageIndexStatus(ctx context.Context, _ emptyParams) (*engine.PageIndexStatusResponse, error) {
	return a.pageIndex.Status(ctx)
}

// --- MCP param structs (transport-layer types, never imported by core engine) ---

type emptyParams struct{}

type memorySearchParams struct {
	Query     string   `json:"query"`
	Limit     int      `json:"limit"`
	Cursor    string   `json:"cursor"`
	SessionID string   `json:"session_id"`
	FromTs    int64    `json:"from_ts"`
	ToTs      int64    `json:"to_ts"`
	HookTypes []string `json:"hook_types"`
}

type memoryTimelineParams struct {
	AnchorIDs []string `json:"anchor_ids"`
	Window    string   `json:"window"`
	Limit     int      `json:"limit"`
	Cursor    string   `json:"cursor"`
	SessionID string   `json:"session_id"`
}

type memoryGetParams struct {
	ObservationID string `json:"observation_id"`
}

type memoryForgetParams struct {
	ObservationID string `json:"observation_id"`
}

type indexStatusParams struct {
	IndexName string `json:"index_name"`
}

type indexBuildParams struct {
	IndexName string `json:"index_name"`
	Mode      string `json:"mode"`
	Scope     struct {
		Paths      []string `json:"paths"`
		Extensions []string `json:"extensions"`
	} `json:"scope"`
}

type indexQueryParams struct {
	IndexName string            `json:"index_name"`
	Query     string            `json:"query"`
	Limit     int               `json:"limit"`
	Cursor    string            `json:"cursor"`
	Filters   map[string]string `json:"filters"`
}

type indexGetParams struct {
	IndexName string `json:"index_name"`
	ID        string `json:"id"`
	Chunk     int    `json:"chunk"`
}

type indexCompactParams struct {
	IndexName string `json:"index_name"`
}

type indexPurgeParams struct {
	IndexName string `json:"index_name"`
}

type pageIndexBuildParams struct {
	Mode string `json:"mode"`
}

type pageIndexSearchParams struct {
	Query      string   `json:"query"`
	Limit      int      `json:"limit"`
	Cursor     string   `json:"cursor"`
	PathPrefix string   `json:"path_prefix"`
	Extensions []string `json:"extensions"`
}

type pageIndexGetPageParams struct {
	PageID string `json:"page_id"`
	Chunk  int    `json:"chunk"`
}
