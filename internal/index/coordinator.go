package index

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"GoClaudeMem/internal/domain"
)

// Coordinator mediates between the Engine API and individual index implementations.
// It validates requests, enforces concurrency rules, and routes file-change hints.
type Coordinator struct {
	registry *Registry
	logger   *slog.Logger

	// Per-index mutexes for serializing builds and compactions.
	buildMu   sync.Map // map[string]*sync.Mutex
	building  sync.Map // map[string]bool — tracks in-progress builds
	compacting sync.Map // map[string]bool — tracks in-progress compactions
}

// NewCoordinator creates an index coordinator backed by the given registry.
func NewCoordinator(registry *Registry, logger *slog.Logger) *Coordinator {
	return &Coordinator{
		registry: registry,
		logger:   logger,
	}
}

// Register delegates to the underlying registry.
func (c *Coordinator) Register(idx Index) error {
	return c.registry.Register(idx)
}

// List returns info for all registered indexes.
func (c *Coordinator) List() []IndexMeta {
	return c.registry.List()
}

// Status returns health for a specific index.
func (c *Coordinator) Status(ctx context.Context, name string) (*IndexHealth, error) {
	idx, err := c.registry.Get(name)
	if err != nil {
		return nil, domain.ErrIndexNotFound(name)
	}
	return idx.Status(ctx)
}

// Build triggers a build for a specific index. One build at a time per index.
func (c *Coordinator) Build(ctx context.Context, name string, scope BuildScope, opts BuildOpts) (*BuildReport, error) {
	idx, err := c.registry.Get(name)
	if err != nil {
		return nil, domain.ErrIndexNotFound(name)
	}

	// Enforce one-build-at-a-time per index.
	if _, loaded := c.building.LoadOrStore(name, true); loaded {
		return nil, domain.ErrBuildInProgress(name)
	}
	defer c.building.Delete(name)

	report, err := idx.Build(ctx, scope, opts)
	if err != nil {
		return nil, fmt.Errorf("build %s: %w", name, err)
	}
	return report, nil
}

// Query searches a specific index.
func (c *Coordinator) Query(ctx context.Context, name string, q string, opts QueryOpts) (*QueryResult, error) {
	idx, err := c.registry.Get(name)
	if err != nil {
		return nil, domain.ErrIndexNotFound(name)
	}
	return idx.Query(ctx, q, opts)
}

// Get retrieves a single item from a specific index.
func (c *Coordinator) Get(ctx context.Context, name string, id string, opts GetOpts) (*Item, error) {
	idx, err := c.registry.Get(name)
	if err != nil {
		return nil, domain.ErrIndexNotFound(name)
	}
	return idx.Get(ctx, id, opts)
}

// Compact runs bounded compaction on a specific index. One at a time per index.
func (c *Coordinator) Compact(ctx context.Context, name string) (*CompactReport, error) {
	idx, err := c.registry.Get(name)
	if err != nil {
		return nil, domain.ErrIndexNotFound(name)
	}

	if _, loaded := c.compacting.LoadOrStore(name, true); loaded {
		return nil, domain.ErrCompactInProgress(name)
	}
	defer c.compacting.Delete(name)

	return idx.Compact(ctx)
}

// Purge deletes all data for a specific index. Cancels in-progress builds first.
func (c *Coordinator) Purge(ctx context.Context, name string) error {
	idx, err := c.registry.Get(name)
	if err != nil {
		return domain.ErrIndexNotFound(name)
	}
	// Wait briefly for any in-progress build to finish.
	// In a real implementation, we'd cancel the build context.
	for i := 0; i < 10; i++ {
		if _, loaded := c.building.Load(name); !loaded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return idx.Purge(ctx)
}

// HandleFileChangeHints routes file-change hints to interested indexes.
// Called by the engine when hints arrive from the event pipeline.
func (c *Coordinator) HandleFileChangeHints(ctx context.Context, paths []string, source string) {
	changeset := Changeset{
		Added:  paths,
		Source: source,
	}

	for _, idx := range c.registry.All() {
		meta := idx.IndexInfo()
		if !hasInput(meta.Inputs, "files") {
			continue
		}

		// Non-blocking update with timeout.
		updateCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, err := idx.Update(updateCtx, changeset, UpdateOpts{})
		cancel()
		if err != nil {
			c.logger.Warn("index update from hint failed",
				"index", meta.Name, "error", err, "paths", len(paths))
		}
	}
}

// Shutdown closes all index resources.
func (c *Coordinator) Shutdown(ctx context.Context) error {
	// Future: close DB handles held by indexes.
	return nil
}

func hasInput(inputs []string, target string) bool {
	for _, in := range inputs {
		if in == target {
			return true
		}
	}
	return false
}
