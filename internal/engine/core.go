package engine

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/index"
	"GoClaudeMem/internal/index/pageindex"
	"GoClaudeMem/internal/memory"
	"GoClaudeMem/internal/pipeline"
	"GoClaudeMem/internal/project"
)

// CoreEngine is the central orchestrator of GoClaudeMem. It owns the Memory Engine,
// Index Coordinator, Event Pipeline, and Project Resolver. It exposes a pure Go API
// consumed by the MCP Adapter. It never imports MCP or transport types.
type CoreEngine struct {
	resolver    *project.Resolver
	cfg         config.Config
	logger      *slog.Logger

	memory      MemoryEngine
	coordinator *index.Coordinator
	registry    *index.Registry
	pipe        *pipeline.Pipeline

	initOnce sync.Once
	initErr  error
	initDone bool

	// Root context for the engine — cancelled on shutdown.
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewCoreEngine creates a new core engine. Call Init to start it.
func NewCoreEngine(resolver *project.Resolver, cfg config.Config, logger *slog.Logger) *CoreEngine {
	ctx, cancel := context.WithCancel(context.Background())
	return &CoreEngine{
		resolver: resolver,
		cfg:      cfg,
		logger:   logger,
		ctx:      ctx,
		cancel:   cancel,
	}
}

// Init performs lazy initialization: creates directories, opens DBs,
// starts the event pipeline, and registers index types.
func (e *CoreEngine) Init(ctx context.Context, projectRoot string) error {
	e.initOnce.Do(func() {
		e.initErr = e.doInit(ctx)
		e.initDone = e.initErr == nil
	})
	return e.initErr
}

func (e *CoreEngine) doInit(ctx context.Context) error {
	e.logger.Info("engine initializing", "root", e.resolver.Root())

	// Phase 2a: Create storage directories.
	if err := e.resolver.EnsureStorageDirs(); err != nil {
		return fmt.Errorf("ensure storage dirs: %w", err)
	}

	// Phase 2b: Append to .gitignore.
	if err := e.resolver.EnsureGitignore(); err != nil {
		e.logger.Warn("failed to update .gitignore", "error", err)
		// Non-fatal.
	}

	// Phase 2c: Initialize memory engine.
	if e.memory == nil {
		memStore, err := memory.OpenStore(e.resolver.MemoryDBPath())
		if err != nil {
			e.logger.Warn("failed to open memory db, using stub", "error", err)
			e.memory = &StubMemoryEngine{}
		} else {
			e.memory = NewMemoryEngineAdapter(memory.NewEngine(memStore, e.cfg.Memory))
		}
	}

	// Phase 2d: Initialize event pipeline.
	e.pipe = pipeline.NewPipeline(
		&pipelineWriterAdapter{memory: e.memory, logger: e.logger},
		e.cfg.Pipeline.QueueCapacity,
		e.cfg.Pipeline.BatchSize,
		e.cfg.Pipeline.FlushIntervalMs,
		e.logger,
	)
	e.pipe.Start(e.ctx)

	// Phase 2e: Initialize index registry and coordinator.
	e.registry = index.NewRegistry()
	e.coordinator = index.NewCoordinator(e.registry, e.logger)

	// Phase 2e-2: Register PageIndex.
	pgIdx := pageindex.New(
		e.resolver.IndexDir("pageindex"),
		e.resolver.Root(),
		e.cfg.Security.MaxFileSizeBytes,
		e.cfg.Security.MaxChunkSizeBytes,
	)
	if err := pgIdx.Open(); err != nil {
		e.logger.Warn("failed to open pageindex, skipping registration", "error", err)
	} else {
		if err := e.registry.Register(pgIdx); err != nil {
			e.logger.Warn("failed to register pageindex", "error", err)
		}
	}

	// Phase 2f: Start hint router goroutine.
	e.wg.Add(1)
	go e.hintRouter()

	// Phase 2g: Clean stale tmp contents.
	if err := e.resolver.CleanTmp(); err != nil {
		e.logger.Warn("failed to clean tmp", "error", err)
	}

	e.logger.Info("engine initialized")
	return nil
}

// ensureInit triggers lazy initialization if not already done.
func (e *CoreEngine) ensureInit(ctx context.Context) error {
	if e.initDone {
		return nil
	}
	return e.Init(ctx, e.resolver.Root())
}

// Shutdown performs graceful shutdown: cancels builds, drains pipeline,
// checkpoints WAL, closes DB handles.
func (e *CoreEngine) Shutdown(ctx context.Context) error {
	e.logger.Info("engine shutting down")

	// 1. Cancel root context (stops builds, hint router).
	e.cancel()

	// 2. Drain event pipeline.
	if e.pipe != nil {
		e.pipe.Shutdown()
	}

	// 3. Shutdown coordinator.
	if e.coordinator != nil {
		if err := e.coordinator.Shutdown(ctx); err != nil {
			e.logger.Warn("coordinator shutdown error", "error", err)
		}
	}

	// 4. Close memory engine.
	if e.memory != nil {
		if err := e.memory.Close(); err != nil {
			e.logger.Warn("memory engine close error", "error", err)
		}
	}

	// 5. Wait for goroutines.
	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		e.logger.Warn("shutdown: goroutine wait timeout")
	}

	e.logger.Info("engine shutdown complete")
	return nil
}

// --- Memory methods ---

func (e *CoreEngine) MemorySearch(ctx context.Context, req MemorySearchRequest) (*MemorySearchResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	return e.memory.Search(ctx, req)
}

func (e *CoreEngine) MemoryTimeline(ctx context.Context, req MemoryTimelineRequest) (*MemoryTimelineResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	return e.memory.Timeline(ctx, req)
}

func (e *CoreEngine) MemoryGet(ctx context.Context, req MemoryGetRequest) (*MemoryGetResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	return e.memory.Get(ctx, req)
}

func (e *CoreEngine) MemoryForget(ctx context.Context, req MemoryForgetRequest) (*MemoryForgetResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	return e.memory.Forget(ctx, req)
}

func (e *CoreEngine) MemoryStatus(ctx context.Context) (*MemoryStatusResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	resp, err := e.memory.Status(ctx)
	if err != nil {
		return nil, err
	}
	// Augment with pipeline stats.
	if e.pipe != nil {
		stats := e.pipe.Stats()
		resp.QueueDepth = int64(stats.QueueDepth)
		resp.EventsDropped = stats.EventsDropped
	}
	return resp, nil
}

func (e *CoreEngine) MemoryPurge(ctx context.Context) error {
	if err := e.ensureInit(ctx); err != nil {
		return err
	}
	return e.memory.Purge(ctx)
}

// --- Index framework methods ---

func (e *CoreEngine) IndexList(ctx context.Context) (*IndexListResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	metas := e.coordinator.List()
	infos := make([]domain.IndexInfo, len(metas))
	for i, m := range metas {
		infos[i] = domain.IndexInfo{
			Name:         m.Name,
			Version:      m.Version,
			Capabilities: m.Capabilities,
		}
		// Enrich with status if available.
		health, err := e.coordinator.Status(ctx, m.Name)
		if err == nil {
			infos[i].Status = domain.IndexStatus(health.Status.String())
			infos[i].EntryCount = int64(health.EntryCount)
			infos[i].StorageBytes = health.StorageBytes
			infos[i].LastBuild = health.LastBuild
		}
	}
	return &IndexListResponse{Indexes: infos}, nil
}

func (e *CoreEngine) IndexStatus(ctx context.Context, req IndexStatusRequest) (*IndexStatusResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	health, err := e.coordinator.Status(ctx, req.IndexName)
	if err != nil {
		return nil, err
	}
	return &IndexStatusResponse{
		IndexDetailedStatus: domain.IndexDetailedStatus{
			IndexInfo: domain.IndexInfo{
				Name:         health.Name,
				Version:      health.Version,
				Status:       domain.IndexStatus(health.Status.String()),
				EntryCount:   int64(health.EntryCount),
				StorageBytes: health.StorageBytes,
				LastBuild:    health.LastBuild,
				Capabilities: health.Capabilities,
			},
			Generation:       health.Generation,
			ManifestChecksum: health.ManifestChecksum,
			ErrorMessage:     health.ErrorMessage,
		},
	}, nil
}

func (e *CoreEngine) IndexBuild(ctx context.Context, req IndexBuildRequest) (*IndexBuildResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	mode := index.BuildIncremental
	switch req.Mode {
	case domain.BuildModeFull:
		mode = index.BuildFull
	case domain.BuildModeValidate:
		mode = index.BuildValidate
	}
	report, err := e.coordinator.Build(ctx, req.IndexName,
		index.BuildScope{Paths: req.Scope.Paths, Extensions: req.Scope.Extensions},
		index.BuildOpts{Mode: mode},
	)
	if err != nil {
		return nil, err
	}
	return &IndexBuildResponse{
		BuildReport: domain.BuildReport{
			IndexName:      report.IndexName,
			Mode:           string(req.Mode),
			FilesScanned:   int64(report.FilesScanned),
			EntriesAdded:   int64(report.EntriesAdded),
			EntriesUpdated: int64(report.EntriesUpdated),
			EntriesRemoved: int64(report.EntriesRemoved),
			DurationMs:     report.DurationMs,
			Errors:         report.Errors,
			Generation:     report.Generation,
			Interrupted:    report.Interrupted,
		},
	}, nil
}

func (e *CoreEngine) IndexQuery(ctx context.Context, req IndexQueryRequest) (*IndexQueryResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	result, err := e.coordinator.Query(ctx, req.IndexName, req.Query,
		index.QueryOpts{Limit: req.Limit, Cursor: req.Cursor, Filters: req.Filters},
	)
	if err != nil {
		return nil, err
	}
	qResults := make([]domain.QueryResult, len(result.Results))
	for i, hit := range result.Results {
		qResults[i] = domain.QueryResult{
			ID:       hit.ID,
			Score:    hit.Score,
			Summary:  hit.Summary,
			Metadata: hit.Metadata,
		}
	}
	return &IndexQueryResponse{
		Results:       qResults,
		TotalEstimate: int64(result.TotalEstimate),
		NextCursor:    result.NextCursor,
	}, nil
}

func (e *CoreEngine) IndexGet(ctx context.Context, req IndexGetRequest) (*IndexGetResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	item, err := e.coordinator.Get(ctx, req.IndexName, req.ID,
		index.GetOpts{Chunk: req.Chunk},
	)
	if err != nil {
		return nil, err
	}
	return &IndexGetResponse{
		IndexItem: domain.IndexItem{
			ID:          item.ID,
			Content:     item.Content,
			Metadata:    item.Metadata,
			Chunk:       item.Chunk,
			TotalChunks: item.TotalChunks,
			ContentHash: item.ContentHash,
		},
	}, nil
}

func (e *CoreEngine) IndexCompact(ctx context.Context, req IndexCompactRequest) (*IndexCompactResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	report, err := e.coordinator.Compact(ctx, req.IndexName)
	if err != nil {
		return nil, err
	}
	return &IndexCompactResponse{
		CompactReport: domain.CompactReport{
			IndexName:        report.IndexName,
			SpaceReclaimed:   report.SpaceReclaimed,
			DurationMs:       report.DurationMs,
			EntriesCompacted: int64(report.EntriesCompacted),
		},
	}, nil
}

func (e *CoreEngine) IndexPurge(ctx context.Context, req IndexPurgeRequest) (*IndexPurgeResponse, error) {
	if err := e.ensureInit(ctx); err != nil {
		return nil, err
	}
	if err := e.coordinator.Purge(ctx, req.IndexName); err != nil {
		return nil, err
	}
	return &IndexPurgeResponse{
		PurgeReport: domain.PurgeReport{
			IndexName: req.IndexName,
			PurgedAt:  time.Now().UnixMilli(),
		},
	}, nil
}

// --- Event ingestion ---

// IngestEvent applies redaction and enqueues the event into the pipeline.
// Called by hook handlers. Never blocks.
func (e *CoreEngine) IngestEvent(ctx context.Context, event domain.HookEvent) error {
	if err := e.ensureInit(ctx); err != nil {
		return err
	}
	// TODO: Apply redaction pipeline here (synchronous, fast).
	// For now, pass through directly.
	e.pipe.Enqueue(event)
	return nil
}

// Resolver returns the project resolver.
func (e *CoreEngine) Resolver() *project.Resolver {
	return e.resolver
}

// Registry returns the index registry for external registration.
func (e *CoreEngine) Registry() *index.Registry {
	return e.registry
}

// Coordinator returns the index coordinator.
func (e *CoreEngine) Coordinator() *index.Coordinator {
	return e.coordinator
}

// PipelineStats returns current pipeline metrics.
func (e *CoreEngine) PipelineStats() pipeline.Stats {
	if e.pipe == nil {
		return pipeline.Stats{}
	}
	return e.pipe.Stats()
}

// SetMemoryEngine allows injecting a real memory engine (e.g., SQLite-backed).
// Must be called before Init.
func (e *CoreEngine) SetMemoryEngine(mem MemoryEngine) {
	e.memory = mem
}

// hintRouter reads file-change hints from the pipeline and forwards them
// to the index coordinator.
func (e *CoreEngine) hintRouter() {
	defer e.wg.Done()
	if e.pipe == nil {
		return
	}
	for {
		select {
		case <-e.ctx.Done():
			return
		case hint, ok := <-e.pipe.HintChannel():
			if !ok {
				return
			}
			e.coordinator.HandleFileChangeHints(e.ctx, hint.Paths, hint.Source)
		}
	}
}

// pipelineWriterAdapter adapts MemoryEngine to the pipeline.EventWriter interface.
type pipelineWriterAdapter struct {
	memory MemoryEngine
	logger *slog.Logger
}

func (a *pipelineWriterAdapter) WriteBatch(ctx context.Context, events []domain.HookEvent) error {
	for _, event := range events {
		if err := a.memory.HandleHook(ctx, event); err != nil {
			a.logger.Warn("pipeline write: event handling failed", "hook", event.Type, "error", err)
			// Continue with remaining events per spec.
		}
	}
	return nil
}
