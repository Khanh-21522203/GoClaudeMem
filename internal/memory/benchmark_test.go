package memory

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/domain"
)

func newBenchStore(b *testing.B) (*Store, func()) {
	b.Helper()
	dbPath := filepath.Join(b.TempDir(), "bench.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		b.Fatal(err)
	}
	return store, func() { store.Close() }
}

func BenchmarkMemorySearch(b *testing.B) {
	store, cleanup := newBenchStore(b)
	defer cleanup()
	e := NewEngine(store, config.Default().Memory)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	// Seed 500 observations.
	for i := 0; i < 500; i++ {
		e.HandleHook(ctx, domain.HookEvent{
			Type: domain.HookUserPromptSubmit, SessionID: "bench-sess",
			Timestamp: now + int64(i*1000),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: fmt.Sprintf("observation %d about database optimization and query performance", i),
			},
		})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Search(ctx, SearchRequest{Query: "database optimization", Limit: 20})
	}
}

func BenchmarkMemoryTimeline(b *testing.B) {
	store, cleanup := newBenchStore(b)
	defer cleanup()
	e := NewEngine(store, config.Default().Memory)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	for i := 0; i < 200; i++ {
		e.HandleHook(ctx, domain.HookEvent{
			Type: domain.HookUserPromptSubmit, SessionID: "bench-sess",
			Timestamp: now + int64(i*1000),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: fmt.Sprintf("timeline observation %d", i),
			},
		})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Timeline(ctx, TimelineRequest{
			SessionID: "bench-sess",
			Limit:     50,
		})
	}
}

func BenchmarkMemoryInsertBatch(b *testing.B) {
	store, cleanup := newBenchStore(b)
	defer cleanup()
	e := NewEngine(store, config.Default().Memory)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.HandleHook(ctx, domain.HookEvent{
			Type: domain.HookUserPromptSubmit, SessionID: "bench-sess",
			Timestamp: now + int64(i*1000),
			Payload: domain.UserPromptSubmitPayload{
				PromptSummary: fmt.Sprintf("batch insert observation %d with some content", i),
				Tags:          []string{"bench", "insert"},
			},
		})
	}
}

func BenchmarkMemoryGet(b *testing.B) {
	store, cleanup := newBenchStore(b)
	defer cleanup()
	e := NewEngine(store, config.Default().Memory)
	ctx := context.Background()

	e.HandleHook(ctx, domain.HookEvent{
		Type: domain.HookUserPromptSubmit, SessionID: "bench-sess",
		Timestamp: time.Now().UnixMilli(),
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "benchmark get observation",
		},
	})
	resp, _ := e.Search(ctx, SearchRequest{Query: "benchmark get", Limit: 1})
	if len(resp.Results) == 0 {
		b.Fatal("no results")
	}
	id := resp.Results[0].ObservationID

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Get(ctx, GetRequest{ObservationID: id})
	}
}
