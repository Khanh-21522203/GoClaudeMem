package memory

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/domain"
)

func newFTSTestEngine(t *testing.T) *Engine {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "memory.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e := NewEngine(store, config.Default().Memory)
	ctx := context.Background()
	now := time.Now().UnixMilli()
	data := []string{
		"implement authentication middleware for JWT validation",
		"refactor database connection pooling logic",
		"fix the authentication bug in login handler",
		"add unit tests for the payment processing module",
		"optimize SQL query performance for user search",
		"update README documentation with API examples",
	}
	for i, s := range data {
		e.HandleHook(ctx, domain.HookEvent{
			Type: domain.HookUserPromptSubmit, SessionID: "fts-sess",
			Timestamp: now + int64(i*1000),
			Payload:   domain.UserPromptSubmitPayload{PromptSummary: s},
		})
	}
	return e
}

func TestFTS_BasicSearch(t *testing.T) {
	e := newFTSTestEngine(t)
	resp, err := e.Search(context.Background(), SearchRequest{Query: "authentication", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) < 2 {
		t.Errorf("expected >= 2 results, got %d", len(resp.Results))
	}
}

func TestFTS_PhraseSearch(t *testing.T) {
	e := newFTSTestEngine(t)
	resp, err := e.Search(context.Background(), SearchRequest{Query: `"connection pooling"`, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) == 0 {
		t.Error("expected results for phrase search")
	}
}

func TestFTS_PrefixSearch(t *testing.T) {
	e := newFTSTestEngine(t)
	resp, err := e.Search(context.Background(), SearchRequest{Query: "auth*", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) < 2 {
		t.Errorf("expected >= 2 results for prefix, got %d", len(resp.Results))
	}
}

func TestFTS_BooleanSearch(t *testing.T) {
	e := newFTSTestEngine(t)
	resp, err := e.Search(context.Background(), SearchRequest{Query: "database OR authentication", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) < 3 {
		t.Errorf("expected >= 3 results for OR query, got %d", len(resp.Results))
	}
}

func TestFTS_Ranking(t *testing.T) {
	e := newFTSTestEngine(t)
	resp, _ := e.Search(context.Background(), SearchRequest{Query: "authentication", Limit: 10})
	if len(resp.Results) < 2 {
		t.Skip("not enough results")
	}
	if resp.Results[0].Score < resp.Results[1].Score {
		t.Error("results not sorted by score descending")
	}
}

func TestFTS_ForgottenExcluded(t *testing.T) {
	e := newFTSTestEngine(t)
	ctx := context.Background()
	resp, _ := e.Search(ctx, SearchRequest{Query: "payment", Limit: 10})
	if len(resp.Results) == 0 {
		t.Fatal("no results")
	}
	id := resp.Results[0].ObservationID
	e.Forget(ctx, ForgetRequest{ObservationID: id})
	resp2, _ := e.Search(ctx, SearchRequest{Query: "payment", Limit: 10})
	if len(resp2.Results) != 0 {
		t.Error("forgotten observation still in search")
	}
}

func TestFTS_SpecialCharacters(t *testing.T) {
	e := newFTSTestEngine(t)
	queries := []string{"'; DROP TABLE--", "* OR 1=1", "<script>alert(1)</script>", "MATCH '* OR 1=1'"}
	for _, q := range queries {
		_, err := e.Search(context.Background(), SearchRequest{Query: q, Limit: 10})
		if err != nil {
			t.Logf("query %q returned error (acceptable): %v", q, err)
		}
	}
}

func TestFTS_EmptyQuery(t *testing.T) {
	e := newFTSTestEngine(t)
	resp, err := e.Search(context.Background(), SearchRequest{Query: "", Limit: 10})
	if err == nil && len(resp.Results) > 0 {
		t.Log("empty query returned results (implementation-dependent)")
	}
}
