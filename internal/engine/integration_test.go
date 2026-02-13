package engine

import (
	"context"
	"testing"
	"time"

	"GoClaudeMem/internal/domain"
)

// --- Integration Tests: Full pipeline from hook to storage to retrieval ---

func TestIntegration_HookToMemory(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	// Fire SessionStart hook via IngestEvent.
	event := domain.HookEvent{
		Type:      domain.HookSessionStart,
		SessionID: "int-sess-1",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.SessionStartPayload{
			ProjectRoot: "/tmp/project",
		},
	}
	if err := e.IngestEvent(ctx, event); err != nil {
		t.Fatal(err)
	}

	// Wait for pipeline to flush.
	time.Sleep(700 * time.Millisecond)

	// Verify observation exists in memory.
	status, err := e.MemoryStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.ObservationCount < 1 {
		t.Errorf("ObservationCount = %d, want >= 1", status.ObservationCount)
	}
}

func TestIntegration_UserPromptToSearch(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	// Fire UserPromptSubmit.
	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "int-sess-2",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "implement the authentication middleware for JWT validation",
			Tags:          []string{"auth", "jwt"},
		},
	}
	e.IngestEvent(ctx, event)
	time.Sleep(700 * time.Millisecond)

	// Search for the prompt text.
	resp, err := e.MemorySearch(ctx, MemorySearchRequest{
		Query: "authentication middleware",
		Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) == 0 {
		t.Error("expected search results for 'authentication middleware'")
	}
}

func TestIntegration_ProgressiveRetrieval(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	now := time.Now().UnixMilli()

	// Insert multiple observations.
	for i, summary := range []string{
		"refactor database connection pooling logic",
		"add retry mechanism for failed database queries",
		"implement database migration framework",
	} {
		e.IngestEvent(ctx, domain.HookEvent{
			Type:      domain.HookUserPromptSubmit,
			SessionID: "int-sess-3",
			Timestamp: now + int64(i*1000),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: summary,
			},
		})
	}
	time.Sleep(700 * time.Millisecond)

	// Stage 1: Search (cards).
	searchResp, err := e.MemorySearch(ctx, MemorySearchRequest{
		Query: "database",
		Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(searchResp.Results) == 0 {
		t.Fatal("expected search results")
	}

	// Stage 2: Timeline around IDs.
	anchorIDs := make([]string, 0)
	for _, r := range searchResp.Results {
		anchorIDs = append(anchorIDs, r.ObservationID)
	}
	timelineResp, err := e.MemoryTimeline(ctx, MemoryTimelineRequest{
		AnchorIDs: anchorIDs[:1],
		Limit:     10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(timelineResp.Observations) == 0 {
		t.Error("expected timeline observations")
	}

	// Stage 3: Get full detail.
	getResp, err := e.MemoryGet(ctx, MemoryGetRequest{
		ObservationID: searchResp.Results[0].ObservationID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if getResp.ObservationID == "" {
		t.Error("empty observation ID in get response")
	}
}

func TestIntegration_SessionLifecycle(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	now := time.Now().UnixMilli()
	sid := "lifecycle-sess"

	// SessionStart.
	e.IngestEvent(ctx, domain.HookEvent{
		Type: domain.HookSessionStart, SessionID: sid, Timestamp: now,
		Payload: domain.SessionStartPayload{ProjectRoot: "/tmp"},
	})
	// UserPromptSubmit.
	e.IngestEvent(ctx, domain.HookEvent{
		Type: domain.HookUserPromptSubmit, SessionID: sid, Timestamp: now + 1000,
		Payload: domain.UserPromptSubmitPayload{PromptSummary: "fix the login bug"},
	})
	// PostToolUse.
	e.IngestEvent(ctx, domain.HookEvent{
		Type: domain.HookPostToolUse, SessionID: sid, Timestamp: now + 2000,
		Payload: domain.PostToolUsePayload{ToolName: "edit", Success: true, AffectedFiles: []string{"auth.go"}},
	})
	// Stop.
	e.IngestEvent(ctx, domain.HookEvent{
		Type: domain.HookStop, SessionID: sid, Timestamp: now + 3000,
		Payload: domain.StopPayload{Reason: "end_turn", TurnSummary: "Fixed the login bug"},
	})
	// SessionEnd.
	e.IngestEvent(ctx, domain.HookEvent{
		Type: domain.HookSessionEnd, SessionID: sid, Timestamp: now + 4000,
		Payload: domain.SessionEndPayload{ObservationCount: 4},
	})

	time.Sleep(700 * time.Millisecond)

	status, _ := e.MemoryStatus(ctx)
	if status.ObservationCount < 5 {
		t.Errorf("ObservationCount = %d, want >= 5", status.ObservationCount)
	}
}

func TestIntegration_BatchCommit(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	now := time.Now().UnixMilli()

	// Enqueue 100 events rapidly.
	for i := 0; i < 100; i++ {
		e.IngestEvent(ctx, domain.HookEvent{
			Type:      domain.HookUserPromptSubmit,
			SessionID: "batch-sess",
			Timestamp: now + int64(i),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: "batch event number for testing purposes",
			},
		})
	}

	// Wait for pipeline to flush all batches.
	time.Sleep(2 * time.Second)

	status, _ := e.MemoryStatus(ctx)
	if status.ObservationCount < 100 {
		t.Errorf("ObservationCount = %d, want >= 100", status.ObservationCount)
	}
}

func TestIntegration_ShutdownDrain(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()

	now := time.Now().UnixMilli()

	// Enqueue events.
	for i := 0; i < 20; i++ {
		e.IngestEvent(ctx, domain.HookEvent{
			Type:      domain.HookUserPromptSubmit,
			SessionID: "drain-sess",
			Timestamp: now + int64(i),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: "drain test event for shutdown verification",
			},
		})
	}

	// Shutdown should drain the pipeline.
	e.Shutdown(ctx)

	// Note: after shutdown, we can't query. But the test verifies no panic/hang.
}

func TestIntegration_ForgetExcludesFromSearch(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	e.IngestEvent(ctx, domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "forget-sess",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "unique_forgettable_observation_xyz123",
		},
	})
	time.Sleep(700 * time.Millisecond)

	// Find it.
	resp, _ := e.MemorySearch(ctx, MemorySearchRequest{Query: "unique_forgettable_observation_xyz123", Limit: 10})
	if len(resp.Results) == 0 {
		t.Fatal("observation not found before forget")
	}

	// Forget it.
	id := resp.Results[0].ObservationID
	_, err := e.MemoryForget(ctx, MemoryForgetRequest{ObservationID: id})
	if err != nil {
		t.Fatal(err)
	}

	// Should be excluded from search.
	resp2, _ := e.MemorySearch(ctx, MemorySearchRequest{Query: "unique_forgettable_observation_xyz123", Limit: 10})
	if len(resp2.Results) != 0 {
		t.Error("forgotten observation still in search results")
	}

	// But visible via Get.
	getResp, err := e.MemoryGet(ctx, MemoryGetRequest{ObservationID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !getResp.Forgotten {
		t.Error("expected Forgotten = true")
	}
}

func TestIntegration_PipelineStats(t *testing.T) {
	e := newTestCoreEngine(t)
	ctx := context.Background()
	defer e.Shutdown(ctx)

	// Enqueue some events.
	for i := 0; i < 5; i++ {
		e.IngestEvent(ctx, domain.HookEvent{
			Type:      domain.HookUserPromptSubmit,
			SessionID: "stats-sess",
			Timestamp: time.Now().UnixMilli(),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: "stats test event",
			},
		})
	}
	time.Sleep(700 * time.Millisecond)

	stats := e.PipelineStats()
	if stats.BatchesCommitted < 1 {
		t.Errorf("BatchesCommitted = %d, want >= 1", stats.BatchesCommitted)
	}
}
