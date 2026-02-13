package engine

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/project"
)

func newTestCoreEngine(t *testing.T) *CoreEngine {
	t.Helper()
	dir := t.TempDir()
	resolver, err := project.NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	cfg := config.Default()
	cfg.Pipeline.FlushIntervalMs = 50 // fast flush for tests
	return NewCoreEngine(resolver, cfg, logger)
}

func TestCoreEngine_Init(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()

	if err := e.Init(ctx, e.resolver.Root()); err != nil {
		t.Fatal(err)
	}
	defer e.Shutdown(ctx)

	// Verify storage dirs were created.
	if e.resolver.StorageDir() == "" {
		t.Error("storage dir empty")
	}
}

func TestCoreEngine_InitIdempotent(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()

	if err := e.Init(ctx, e.resolver.Root()); err != nil {
		t.Fatal(err)
	}
	// Second init should be a no-op.
	if err := e.Init(ctx, e.resolver.Root()); err != nil {
		t.Fatal(err)
	}
	defer e.Shutdown(ctx)
}

func TestCoreEngine_MemorySearch(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	resp, err := e.MemorySearch(ctx, MemorySearchRequest{Query: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil {
		t.Error("expected non-nil response")
	}
}

func TestCoreEngine_MemoryTimeline(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	resp, err := e.MemoryTimeline(ctx, MemoryTimelineRequest{Window: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil {
		t.Error("expected non-nil response")
	}
}

func TestCoreEngine_MemoryGet_NotFound(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	_, err := e.MemoryGet(ctx, MemoryGetRequest{ObservationID: "nonexistent"})
	if err == nil {
		t.Error("expected error for nonexistent observation")
	}
}

func TestCoreEngine_MemoryForget_NotFound(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	_, err := e.MemoryForget(ctx, MemoryForgetRequest{ObservationID: "nonexistent"})
	if err == nil {
		t.Error("expected error")
	}
}

func TestCoreEngine_MemoryStatus(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	resp, err := e.MemoryStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if resp.FTSStatus != domain.FTSHealthy {
		t.Errorf("FTSStatus = %q, want healthy", resp.FTSStatus)
	}
}

func TestCoreEngine_MemoryPurge(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	if err := e.MemoryPurge(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCoreEngine_IndexList_WithPageIndex(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	resp, err := e.IndexList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// PageIndex is auto-registered during init.
	if len(resp.Indexes) != 1 {
		t.Errorf("expected 1 index (pageindex), got %d", len(resp.Indexes))
	}
}

func TestCoreEngine_IndexStatus_NotFound(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	_, err := e.IndexStatus(ctx, IndexStatusRequest{IndexName: "nonexistent"})
	if err == nil {
		t.Error("expected error")
	}
}

func TestCoreEngine_IngestEvent(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	err := e.IngestEvent(ctx, domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "s1",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "test prompt",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoreEngine_PipelineStats(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	if err := e.Init(ctx, e.resolver.Root()); err != nil {
		t.Fatal(err)
	}
	defer e.Shutdown(ctx)

	stats := e.PipelineStats()
	if stats.QueueCapacity == 0 {
		t.Error("expected non-zero queue capacity")
	}
}

func TestCoreEngine_Shutdown(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	if err := e.Init(ctx, e.resolver.Root()); err != nil {
		t.Fatal(err)
	}

	if err := e.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}
