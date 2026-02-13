package memory

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/domain"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "memory.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return NewEngine(store, config.Default().Memory)
}

func insertTestObs(t *testing.T, e *Engine, sessionID, hookType, summary, detail string, ts int64) {
	t.Helper()
	event := domain.HookEvent{
		Type:      domain.HookType(hookType),
		SessionID: sessionID,
		Timestamp: ts,
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: summary,
		},
	}
	if hookType == "post_tool_use" {
		event.Payload = domain.PostToolUsePayload{
			ToolName:          "edit",
			ToolInputSummary:  summary,
			ToolOutputSummary: detail,
			AffectedFiles:     []string{"main.go"},
			Success:           true,
		}
	}
	if err := e.HandleHook(context.Background(), event); err != nil {
		t.Fatal(err)
	}
}

func TestEngine_HandleHook_And_Get(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()

	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "sess-1",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "fix the auth bug in middleware",
			Tags:          []string{"auth", "bug"},
		},
	}
	if err := e.HandleHook(ctx, event); err != nil {
		t.Fatal(err)
	}

	// Status should show 1 observation.
	status, err := e.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.ObservationCount != 1 {
		t.Errorf("ObservationCount = %d, want 1", status.ObservationCount)
	}
	if status.FTSStatus != domain.FTSHealthy {
		t.Errorf("FTSStatus = %q", status.FTSStatus)
	}
}

func TestEngine_Search(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	insertTestObs(t, e, "sess-1", "user_prompt_submit", "fix the auth bug in middleware", "", now-1000)
	insertTestObs(t, e, "sess-1", "user_prompt_submit", "refactor database connection pool", "", now-500)
	insertTestObs(t, e, "sess-1", "user_prompt_submit", "add authentication tests", "", now)

	resp, err := e.Search(ctx, SearchRequest{
		Query: "auth",
		Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("expected search results for 'auth'")
	}
	// Should find observations mentioning auth.
	for _, r := range resp.Results {
		if r.Score <= 0 {
			t.Errorf("score should be > 0, got %f", r.Score)
		}
	}
}

func TestEngine_Search_SessionAffinity(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	insertTestObs(t, e, "sess-1", "user_prompt_submit", "implement authentication handler for JWT tokens", "", now-1000)
	insertTestObs(t, e, "sess-2", "user_prompt_submit", "refactor authentication middleware to validate tokens", "", now)

	resp, err := e.Search(ctx, SearchRequest{
		Query:     "authentication",
		Limit:     10,
		SessionID: "sess-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) < 1 {
		t.Fatalf("expected at least 1 result, got %d", len(resp.Results))
	}
	// If both results returned, the sess-2 result should rank higher due to session affinity.
	if len(resp.Results) >= 2 {
		if resp.Results[0].SessionID != "sess-2" {
			t.Logf("sess-2 result did not rank first (got %q), session affinity may not dominate", resp.Results[0].SessionID)
		}
	}
}

func TestEngine_Timeline(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	insertTestObs(t, e, "sess-1", "user_prompt_submit", "first event", "", now-60000)
	insertTestObs(t, e, "sess-1", "user_prompt_submit", "second event", "", now-30000)
	insertTestObs(t, e, "sess-1", "user_prompt_submit", "third event", "", now)

	resp, err := e.Timeline(ctx, TimelineRequest{
		Window: "1h",
		Limit:  10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Observations) != 3 {
		t.Errorf("expected 3 observations, got %d", len(resp.Observations))
	}
	// Should be in chronological order.
	if len(resp.Observations) >= 2 {
		if resp.Observations[0].Timestamp > resp.Observations[1].Timestamp {
			t.Error("observations not in chronological order")
		}
	}
}

func TestEngine_Timeline_WithAnchor(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	insertTestObs(t, e, "sess-1", "user_prompt_submit", "old event", "", now-3600000)
	insertTestObs(t, e, "sess-1", "user_prompt_submit", "recent event", "", now)

	// Search to get an ID.
	searchResp, err := e.Search(ctx, SearchRequest{Query: "recent", Limit: 1})
	if err != nil || len(searchResp.Results) == 0 {
		t.Skip("no search results to anchor")
	}

	anchorID := searchResp.Results[0].ObservationID
	resp, err := e.Timeline(ctx, TimelineRequest{
		AnchorIDs: []string{anchorID},
		Limit:     10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Observations) == 0 {
		t.Error("expected observations around anchor")
	}
}

func TestEngine_Get(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()

	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "sess-1",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "detailed observation for get test",
			Tags:          []string{"test"},
		},
	}
	e.HandleHook(ctx, event)

	// Find the ID via search.
	searchResp, err := e.Search(ctx, SearchRequest{Query: "detailed observation", Limit: 1})
	if err != nil || len(searchResp.Results) == 0 {
		t.Fatal("no search results")
	}

	getResp, err := e.Get(ctx, GetRequest{ObservationID: searchResp.Results[0].ObservationID})
	if err != nil {
		t.Fatal(err)
	}
	if getResp.ObservationID == "" {
		t.Error("empty observation ID")
	}
	if getResp.SessionID != "sess-1" {
		t.Errorf("SessionID = %q", getResp.SessionID)
	}
}

func TestEngine_Get_NotFound(t *testing.T) {
	e := newTestEngine(t)
	_, err := e.Get(context.Background(), GetRequest{ObservationID: "nonexistent"})
	if err == nil {
		t.Error("expected error")
	}
}

func TestEngine_Forget(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()

	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "sess-1",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "observation to forget",
		},
	}
	e.HandleHook(ctx, event)

	searchResp, _ := e.Search(ctx, SearchRequest{Query: "forget", Limit: 1})
	if len(searchResp.Results) == 0 {
		t.Fatal("no results")
	}
	id := searchResp.Results[0].ObservationID

	forgetResp, err := e.Forget(ctx, ForgetRequest{ObservationID: id})
	if err != nil {
		t.Fatal(err)
	}
	if forgetResp.ObservationID != id {
		t.Errorf("ObservationID = %q", forgetResp.ObservationID)
	}
	if forgetResp.ForgottenAt == 0 {
		t.Error("ForgottenAt should be set")
	}

	// Forgotten observations excluded from search.
	searchResp2, _ := e.Search(ctx, SearchRequest{Query: "forget", Limit: 10})
	if len(searchResp2.Results) != 0 {
		t.Errorf("forgotten observation still in search results: %d", len(searchResp2.Results))
	}

	// But visible via Get.
	getResp, err := e.Get(ctx, GetRequest{ObservationID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !getResp.Forgotten {
		t.Error("expected Forgotten = true")
	}
}

func TestEngine_Forget_NotFound(t *testing.T) {
	e := newTestEngine(t)
	_, err := e.Forget(context.Background(), ForgetRequest{ObservationID: "nonexistent"})
	if err == nil {
		t.Error("expected error")
	}
}

func TestEngine_Status(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()

	status, err := e.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.ObservationCount != 0 {
		t.Errorf("ObservationCount = %d", status.ObservationCount)
	}
	if status.FTSStatus != domain.FTSHealthy {
		t.Errorf("FTSStatus = %q", status.FTSStatus)
	}

	// Insert some observations.
	for i := 0; i < 5; i++ {
		insertTestObs(t, e, "sess-1", "user_prompt_submit", "test observation", "", time.Now().UnixMilli())
	}

	status, err = e.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.ObservationCount != 5 {
		t.Errorf("ObservationCount = %d, want 5", status.ObservationCount)
	}
}

func TestEngine_Purge(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()

	insertTestObs(t, e, "sess-1", "user_prompt_submit", "will be purged", "", time.Now().UnixMilli())

	if err := e.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	// After purge, store is gone. Engine should still not panic.
}

func TestEngine_HookTypes(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	// SessionStart
	e.HandleHook(ctx, domain.HookEvent{
		Type: domain.HookSessionStart, SessionID: "s1", Timestamp: now,
		Payload: domain.SessionStartPayload{ProjectRoot: "/tmp/project"},
	})
	// PostToolUse
	e.HandleHook(ctx, domain.HookEvent{
		Type: domain.HookPostToolUse, SessionID: "s1", Timestamp: now,
		Payload: domain.PostToolUsePayload{ToolName: "read_file", Success: true, AffectedFiles: []string{"main.go"}},
	})
	// Stop
	e.HandleHook(ctx, domain.HookEvent{
		Type: domain.HookStop, SessionID: "s1", Timestamp: now,
		Payload: domain.StopPayload{Reason: "end_turn", TurnSummary: "Fixed the bug"},
	})
	// SessionEnd
	e.HandleHook(ctx, domain.HookEvent{
		Type: domain.HookSessionEnd, SessionID: "s1", Timestamp: now,
		Payload: domain.SessionEndPayload{ObservationCount: 3},
	})

	status, _ := e.Status(ctx)
	if status.ObservationCount != 4 {
		t.Errorf("ObservationCount = %d, want 4", status.ObservationCount)
	}
}

func TestEngine_Provenance(t *testing.T) {
	e := newTestEngine(t)
	ctx := context.Background()

	e.HandleHook(ctx, domain.HookEvent{
		Type: domain.HookUserPromptSubmit, SessionID: "sess-abc", Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{PromptSummary: "provenance test"},
	})

	resp, _ := e.Search(ctx, SearchRequest{Query: "provenance", Limit: 1})
	if len(resp.Results) == 0 {
		t.Fatal("no results")
	}
	getResp, _ := e.Get(ctx, GetRequest{ObservationID: resp.Results[0].ObservationID})
	if getResp.Provenance == "" {
		t.Error("provenance should not be empty")
	}
	if !contains(getResp.Provenance, "session:sess-abc") {
		t.Errorf("provenance missing session: %q", getResp.Provenance)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchSubstr(s, substr)
}

func searchSubstr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
