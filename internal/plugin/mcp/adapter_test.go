package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/engine"
)

func newTestAdapter() *Adapter {
	return NewAdapter(
		&engine.StubMemoryEngine{},
		&engine.StubIndexEngine{},
		&engine.StubPageIndexEngine{},
	)
}

func TestDispatch_MemorySearch(t *testing.T) {
	a := newTestAdapter()
	params := `{"query": "test query", "limit": 5}`
	result, err := a.Dispatch(context.Background(), "memory.search", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.MemorySearchResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Results == nil {
		t.Error("expected non-nil results")
	}
}

func TestDispatch_MemorySearch_MissingQuery(t *testing.T) {
	a := newTestAdapter()
	params := `{}`
	_, err := a.Dispatch(context.Background(), "memory.search", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing query")
	}
	de, ok := err.(*domain.DomainError)
	if !ok {
		t.Fatalf("expected DomainError, got %T", err)
	}
	if de.Code != domain.CodeInvalidParams {
		t.Errorf("code = %d, want %d", de.Code, domain.CodeInvalidParams)
	}
}

func TestDispatch_MemoryTimeline(t *testing.T) {
	a := newTestAdapter()
	params := `{"window": "4h", "limit": 10}`
	result, err := a.Dispatch(context.Background(), "memory.timeline", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.MemoryTimelineResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
}

func TestDispatch_MemoryTimeline_Defaults(t *testing.T) {
	a := newTestAdapter()
	params := `{}`
	result, err := a.Dispatch(context.Background(), "memory.timeline", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Error("expected non-nil result")
	}
}

func TestDispatch_MemoryGet_NotFound(t *testing.T) {
	a := newTestAdapter()
	params := `{"observation_id": "nonexistent"}`
	_, err := a.Dispatch(context.Background(), "memory.get", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error")
	}
	de, ok := err.(*domain.DomainError)
	if !ok {
		t.Fatalf("expected DomainError, got %T", err)
	}
	if de.Code != domain.CodeObservationNotFound {
		t.Errorf("code = %d, want %d", de.Code, domain.CodeObservationNotFound)
	}
}

func TestDispatch_MemoryGet_MissingID(t *testing.T) {
	a := newTestAdapter()
	params := `{}`
	_, err := a.Dispatch(context.Background(), "memory.get", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing observation_id")
	}
}

func TestDispatch_MemoryForget_NotFound(t *testing.T) {
	a := newTestAdapter()
	params := `{"observation_id": "nonexistent"}`
	_, err := a.Dispatch(context.Background(), "memory.forget", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDispatch_MemoryStatus(t *testing.T) {
	a := newTestAdapter()
	result, err := a.Dispatch(context.Background(), "memory.status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.MemoryStatusResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.FTSStatus != domain.FTSMissing {
		t.Errorf("fts_status = %q, want %q", resp.FTSStatus, domain.FTSMissing)
	}
}

func TestDispatch_IndexList(t *testing.T) {
	a := newTestAdapter()
	result, err := a.Dispatch(context.Background(), "index.list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.IndexListResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
}

func TestDispatch_IndexStatus_NotFound(t *testing.T) {
	a := newTestAdapter()
	params := `{"index_name": "nonexistent"}`
	_, err := a.Dispatch(context.Background(), "index.status", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error")
	}
	de := err.(*domain.DomainError)
	if de.Code != domain.CodeIndexNotFound {
		t.Errorf("code = %d, want %d", de.Code, domain.CodeIndexNotFound)
	}
}

func TestDispatch_IndexBuild_NotFound(t *testing.T) {
	a := newTestAdapter()
	params := `{"index_name": "nonexistent"}`
	_, err := a.Dispatch(context.Background(), "index.build", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDispatch_IndexQuery_MissingParams(t *testing.T) {
	a := newTestAdapter()
	params := `{"index_name": "pageindex"}`
	_, err := a.Dispatch(context.Background(), "index.query", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing query")
	}
}

func TestDispatch_IndexGet_MissingID(t *testing.T) {
	a := newTestAdapter()
	params := `{"index_name": "pageindex"}`
	_, err := a.Dispatch(context.Background(), "index.get", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestDispatch_IndexCompact_MissingName(t *testing.T) {
	a := newTestAdapter()
	params := `{}`
	_, err := a.Dispatch(context.Background(), "index.compact", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing index_name")
	}
}

func TestDispatch_IndexPurge_MissingName(t *testing.T) {
	a := newTestAdapter()
	params := `{}`
	_, err := a.Dispatch(context.Background(), "index.purge", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing index_name")
	}
}

func TestDispatch_PageIndexBuild(t *testing.T) {
	a := newTestAdapter()
	result, err := a.Dispatch(context.Background(), "pageindex.build", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.PageIndexBuildResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.IndexName != "pageindex" {
		t.Errorf("index_name = %q, want pageindex", resp.IndexName)
	}
}

func TestDispatch_PageIndexSearch_MissingQuery(t *testing.T) {
	a := newTestAdapter()
	params := `{}`
	_, err := a.Dispatch(context.Background(), "pageindex.search", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error for missing query")
	}
}

func TestDispatch_PageIndexSearch(t *testing.T) {
	a := newTestAdapter()
	params := `{"query": "main", "limit": 5}`
	result, err := a.Dispatch(context.Background(), "pageindex.search", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.PageIndexSearchResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
}

func TestDispatch_PageIndexGetPage_NotFound(t *testing.T) {
	a := newTestAdapter()
	params := `{"page_id": "nonexistent"}`
	_, err := a.Dispatch(context.Background(), "pageindex.getPage", json.RawMessage(params))
	if err == nil {
		t.Fatal("expected error")
	}
	de := err.(*domain.DomainError)
	if de.Code != domain.CodePageNotFound {
		t.Errorf("code = %d, want %d", de.Code, domain.CodePageNotFound)
	}
}

func TestDispatch_PageIndexStatus(t *testing.T) {
	a := newTestAdapter()
	result, err := a.Dispatch(context.Background(), "pageindex.status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp engine.PageIndexStatusResponse
	if err := json.Unmarshal(result, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Name != "pageindex" {
		t.Errorf("name = %q, want pageindex", resp.Name)
	}
}

func TestDispatch_UnknownTool(t *testing.T) {
	a := newTestAdapter()
	_, err := a.Dispatch(context.Background(), "unknown.tool", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error for unknown tool")
	}
	de := err.(*domain.DomainError)
	if de.Code != domain.CodeMethodNotFound {
		t.Errorf("code = %d, want %d", de.Code, domain.CodeMethodNotFound)
	}
}

func TestDispatch_InvalidJSON(t *testing.T) {
	a := newTestAdapter()
	_, err := a.Dispatch(context.Background(), "memory.search", json.RawMessage(`{invalid`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestDispatch_LimitClamping(t *testing.T) {
	a := newTestAdapter()
	// Limit > 50 should be clamped to 50 for memory.search
	params := `{"query": "test", "limit": 999}`
	result, err := a.Dispatch(context.Background(), "memory.search", json.RawMessage(params))
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Error("expected non-nil result")
	}
}

func TestAllToolDefinitions(t *testing.T) {
	tools := AllToolDefinitions()
	if len(tools) != 16 {
		t.Errorf("expected 16 tools, got %d", len(tools))
	}

	names := make(map[string]bool)
	for _, tool := range tools {
		if tool.Name == "" {
			t.Error("tool has empty name")
		}
		if tool.Description == "" {
			t.Errorf("tool %q has empty description", tool.Name)
		}
		if names[tool.Name] {
			t.Errorf("duplicate tool name: %s", tool.Name)
		}
		names[tool.Name] = true
	}

	// Verify all expected tools are present.
	expected := []string{
		"memory.search", "memory.timeline", "memory.get", "memory.forget", "memory.status",
		"index.list", "index.status", "index.build", "index.query", "index.get", "index.compact", "index.purge",
		"pageindex.build", "pageindex.search", "pageindex.getPage", "pageindex.status",
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("missing tool: %s", name)
		}
	}
}
