package pipeline

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"GoClaudeMem/internal/domain"
)

// mockWriter records batches written by the pipeline.
type mockWriter struct {
	mu      sync.Mutex
	batches [][]domain.HookEvent
	err     error
}

func (m *mockWriter) WriteBatch(_ context.Context, events []domain.HookEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	cp := make([]domain.HookEvent, len(events))
	copy(cp, events)
	m.batches = append(m.batches, cp)
	return nil
}

func (m *mockWriter) totalEvents() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, b := range m.batches {
		n += len(b)
	}
	return n
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
}

func TestPipeline_EnqueueAndCommit(t *testing.T) {
	w := &mockWriter{}
	p := NewPipeline(w, 256, 10, 50, newTestLogger())

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	// Enqueue events.
	for i := 0; i < 25; i++ {
		p.Enqueue(domain.HookEvent{
			Type:      domain.HookUserPromptSubmit,
			SessionID: "s1",
			Timestamp: int64(i),
		})
	}

	// Wait for batches to commit.
	time.Sleep(300 * time.Millisecond)

	cancel()
	p.Shutdown()

	total := w.totalEvents()
	if total != 25 {
		t.Errorf("total events written = %d, want 25", total)
	}
}

func TestPipeline_Stats(t *testing.T) {
	w := &mockWriter{}
	p := NewPipeline(w, 256, 64, 50, newTestLogger())

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	stats := p.Stats()
	if stats.QueueCapacity != 256 {
		t.Errorf("QueueCapacity = %d, want 256", stats.QueueCapacity)
	}
	if stats.QueueDepth != 0 {
		t.Errorf("QueueDepth = %d, want 0", stats.QueueDepth)
	}

	cancel()
	p.Shutdown()
}

func TestPipeline_FileChangeHints(t *testing.T) {
	w := &mockWriter{}
	p := NewPipeline(w, 256, 10, 50, newTestLogger())

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	// Enqueue a PostToolUse event with affected_files.
	p.Enqueue(domain.HookEvent{
		Type:      domain.HookPostToolUse,
		SessionID: "s1",
		Timestamp: 1,
		Payload: domain.PostToolUsePayload{
			ToolName:      "write_file",
			AffectedFiles: []string{"/src/main.go", "/src/util.go"},
			Success:       true,
		},
	})

	// Read hint from channel.
	select {
	case hint := <-p.HintChannel():
		if len(hint.Paths) != 2 {
			t.Errorf("hint paths = %d, want 2", len(hint.Paths))
		}
		if hint.Source != "hook:PostToolUse" {
			t.Errorf("hint source = %q", hint.Source)
		}
	case <-time.After(500 * time.Millisecond):
		t.Error("timeout waiting for file-change hint")
	}

	cancel()
	p.Shutdown()
}

func TestPipeline_ShutdownDrains(t *testing.T) {
	w := &mockWriter{}
	// Large flush interval so events won't commit during normal operation.
	p := NewPipeline(w, 256, 64, 5000, newTestLogger())

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	for i := 0; i < 5; i++ {
		p.Enqueue(domain.HookEvent{
			Type:      domain.HookStop,
			SessionID: "s1",
			Timestamp: int64(i),
		})
	}

	// Cancel and shutdown — should drain remaining events.
	cancel()
	p.Shutdown()

	total := w.totalEvents()
	if total != 5 {
		t.Errorf("total events after shutdown drain = %d, want 5", total)
	}
}

func TestPipeline_NoEventsNoWrite(t *testing.T) {
	w := &mockWriter{}
	p := NewPipeline(w, 256, 64, 50, newTestLogger())

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	time.Sleep(200 * time.Millisecond)

	cancel()
	p.Shutdown()

	if w.totalEvents() != 0 {
		t.Errorf("expected 0 events written, got %d", w.totalEvents())
	}
}
