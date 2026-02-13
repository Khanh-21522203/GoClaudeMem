package engine

import (
	"context"

	"GoClaudeMem/internal/domain"
)

// StubMemoryEngine is a no-op implementation of MemoryEngine for bootstrapping.
// It will be replaced by the real SQLite-backed implementation.
type StubMemoryEngine struct{}

var _ MemoryEngine = (*StubMemoryEngine)(nil)

func (s *StubMemoryEngine) Search(_ context.Context, _ MemorySearchRequest) (*MemorySearchResponse, error) {
	return &MemorySearchResponse{Results: []MemorySearchResult{}}, nil
}

func (s *StubMemoryEngine) Timeline(_ context.Context, _ MemoryTimelineRequest) (*MemoryTimelineResponse, error) {
	return &MemoryTimelineResponse{Observations: []MemoryTimelineEntry{}}, nil
}

func (s *StubMemoryEngine) Get(_ context.Context, req MemoryGetRequest) (*MemoryGetResponse, error) {
	return nil, domain.ErrObservationNotFound(req.ObservationID)
}

func (s *StubMemoryEngine) Forget(_ context.Context, req MemoryForgetRequest) (*MemoryForgetResponse, error) {
	return nil, domain.ErrObservationNotFound(req.ObservationID)
}

func (s *StubMemoryEngine) Status(_ context.Context) (*MemoryStatusResponse, error) {
	return &MemoryStatusResponse{
		FTSStatus: domain.FTSMissing,
	}, nil
}

func (s *StubMemoryEngine) HandleHook(_ context.Context, _ domain.HookEvent) error {
	return nil
}

func (s *StubMemoryEngine) Purge(_ context.Context) error {
	return nil
}

func (s *StubMemoryEngine) Close() error {
	return nil
}

// StubIndexEngine is a no-op implementation of IndexEngine for bootstrapping.
type StubIndexEngine struct{}

var _ IndexEngine = (*StubIndexEngine)(nil)

func (s *StubIndexEngine) List(_ context.Context) (*IndexListResponse, error) {
	return &IndexListResponse{Indexes: []domain.IndexInfo{}}, nil
}

func (s *StubIndexEngine) Status(_ context.Context, req IndexStatusRequest) (*IndexStatusResponse, error) {
	return nil, domain.ErrIndexNotFound(req.IndexName)
}

func (s *StubIndexEngine) Build(_ context.Context, req IndexBuildRequest) (*IndexBuildResponse, error) {
	return nil, domain.ErrIndexNotFound(req.IndexName)
}

func (s *StubIndexEngine) Query(_ context.Context, req IndexQueryRequest) (*IndexQueryResponse, error) {
	return nil, domain.ErrIndexNotFound(req.IndexName)
}

func (s *StubIndexEngine) Get(_ context.Context, req IndexGetRequest) (*IndexGetResponse, error) {
	return nil, domain.ErrIndexNotFound(req.IndexName)
}

func (s *StubIndexEngine) Compact(_ context.Context, req IndexCompactRequest) (*IndexCompactResponse, error) {
	return nil, domain.ErrIndexNotFound(req.IndexName)
}

func (s *StubIndexEngine) Purge(_ context.Context, req IndexPurgeRequest) (*IndexPurgeResponse, error) {
	return nil, domain.ErrIndexNotFound(req.IndexName)
}

func (s *StubIndexEngine) Close() error {
	return nil
}

// StubPageIndexEngine is a no-op implementation of PageIndexEngine for bootstrapping.
type StubPageIndexEngine struct{}

var _ PageIndexEngine = (*StubPageIndexEngine)(nil)

func (s *StubPageIndexEngine) Build(_ context.Context, _ PageIndexBuildRequest) (*PageIndexBuildResponse, error) {
	return &PageIndexBuildResponse{
		BuildReport: domain.BuildReport{IndexName: "pageindex", Mode: "incremental"},
	}, nil
}

func (s *StubPageIndexEngine) Search(_ context.Context, _ PageIndexSearchRequest) (*PageIndexSearchResponse, error) {
	return &PageIndexSearchResponse{Results: []domain.PageSearchResult{}}, nil
}

func (s *StubPageIndexEngine) GetPage(_ context.Context, req PageIndexGetPageRequest) (*PageIndexGetPageResponse, error) {
	return nil, domain.ErrPageNotFound(req.PageID)
}

func (s *StubPageIndexEngine) Status(_ context.Context) (*PageIndexStatusResponse, error) {
	return &PageIndexStatusResponse{
		IndexDetailedStatus: domain.IndexDetailedStatus{
			IndexInfo: domain.IndexInfo{
				Name:    "pageindex",
				Version: "0.1.0",
				Status:  domain.IndexStatusEmpty,
			},
		},
	}, nil
}
