package engine

import (
	"context"

	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/memory"
)

// MemoryEngineAdapter wraps memory.Engine to implement the engine.MemoryEngine interface.
type MemoryEngineAdapter struct {
	mem *memory.Engine
}

var _ MemoryEngine = (*MemoryEngineAdapter)(nil)

// NewMemoryEngineAdapter creates an adapter from memory.Engine to engine.MemoryEngine.
func NewMemoryEngineAdapter(mem *memory.Engine) *MemoryEngineAdapter {
	return &MemoryEngineAdapter{mem: mem}
}

func (a *MemoryEngineAdapter) Search(ctx context.Context, req MemorySearchRequest) (*MemorySearchResponse, error) {
	resp, err := a.mem.Search(ctx, memory.SearchRequest{
		Query:     req.Query,
		Limit:     req.Limit,
		Cursor:    req.Cursor,
		SessionID: req.SessionID,
		FromTs:    req.FromTs,
		ToTs:      req.ToTs,
		HookTypes: req.HookTypes,
	})
	if err != nil {
		return nil, err
	}
	results := make([]MemorySearchResult, len(resp.Results))
	for i, r := range resp.Results {
		results[i] = MemorySearchResult{
			ObservationID: r.ObservationID,
			SessionID:     r.SessionID,
			Timestamp:     r.Timestamp,
			HookType:      r.HookType,
			Summary:       r.Summary,
			Tags:          r.Tags,
			Score:         r.Score,
		}
	}
	return &MemorySearchResponse{
		Results:       results,
		TotalEstimate: resp.TotalEstimate,
		NextCursor:    resp.NextCursor,
	}, nil
}

func (a *MemoryEngineAdapter) Timeline(ctx context.Context, req MemoryTimelineRequest) (*MemoryTimelineResponse, error) {
	resp, err := a.mem.Timeline(ctx, memory.TimelineRequest{
		AnchorIDs: req.AnchorIDs,
		Window:    req.Window,
		Limit:     req.Limit,
		Cursor:    req.Cursor,
		SessionID: req.SessionID,
	})
	if err != nil {
		return nil, err
	}
	entries := make([]MemoryTimelineEntry, len(resp.Observations))
	for i, o := range resp.Observations {
		entries[i] = MemoryTimelineEntry{
			ObservationID: o.ObservationID,
			SessionID:     o.SessionID,
			Timestamp:     o.Timestamp,
			HookType:      o.HookType,
			Summary:       o.Summary,
			Tags:          o.Tags,
			Provenance:    o.Provenance,
		}
	}
	return &MemoryTimelineResponse{
		Observations: entries,
		WindowStart:  resp.WindowStart,
		WindowEnd:    resp.WindowEnd,
		NextCursor:   resp.NextCursor,
	}, nil
}

func (a *MemoryEngineAdapter) Get(ctx context.Context, req MemoryGetRequest) (*MemoryGetResponse, error) {
	resp, err := a.mem.Get(ctx, memory.GetRequest{ObservationID: req.ObservationID})
	if err != nil {
		return nil, err
	}
	return &MemoryGetResponse{Observation: resp.Observation}, nil
}

func (a *MemoryEngineAdapter) Forget(ctx context.Context, req MemoryForgetRequest) (*MemoryForgetResponse, error) {
	resp, err := a.mem.Forget(ctx, memory.ForgetRequest{ObservationID: req.ObservationID})
	if err != nil {
		return nil, err
	}
	return &MemoryForgetResponse{
		ObservationID: resp.ObservationID,
		ForgottenAt:   resp.ForgottenAt,
	}, nil
}

func (a *MemoryEngineAdapter) Status(ctx context.Context) (*MemoryStatusResponse, error) {
	resp, err := a.mem.Status(ctx)
	if err != nil {
		return nil, err
	}
	return &MemoryStatusResponse{
		DBSizeBytes:      resp.DBSizeBytes,
		ObservationCount: resp.ObservationCount,
		ForgottenCount:   resp.ForgottenCount,
		SessionCount:     resp.SessionCount,
		OldestTimestamp:  resp.OldestTimestamp,
		NewestTimestamp:  resp.NewestTimestamp,
		FTSStatus:        resp.FTSStatus,
		QueueDepth:       resp.QueueDepth,
		EventsDropped:    resp.EventsDropped,
		MaxDBSizeBytes:   resp.MaxDBSizeBytes,
		DBUsagePercent:   resp.DBUsagePercent,
	}, nil
}

func (a *MemoryEngineAdapter) HandleHook(ctx context.Context, event domain.HookEvent) error {
	return a.mem.HandleHook(ctx, event)
}

func (a *MemoryEngineAdapter) Purge(ctx context.Context) error {
	return a.mem.Purge(ctx)
}

func (a *MemoryEngineAdapter) Close() error {
	return a.mem.Close()
}
