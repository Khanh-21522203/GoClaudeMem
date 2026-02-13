package index

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"
)

func newTestCoordinator() *Coordinator {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	reg := NewRegistry()
	reg.Register(newStubIndex("pageindex", "0.1.0"))
	reg.Register(newStubIndex("symbolindex", "0.2.0"))
	return NewCoordinator(reg, logger)
}

func TestCoordinator_List(t *testing.T) {
	c := newTestCoordinator()
	metas := c.List()
	if len(metas) != 2 {
		t.Errorf("List returned %d, want 2", len(metas))
	}
}

func TestCoordinator_Status(t *testing.T) {
	c := newTestCoordinator()
	health, err := c.Status(context.Background(), "pageindex")
	if err != nil {
		t.Fatal(err)
	}
	if health.Name != "pageindex" {
		t.Errorf("name = %q", health.Name)
	}
	if health.Status != IndexReady {
		t.Errorf("status = %v, want IndexReady", health.Status)
	}
}

func TestCoordinator_Status_NotFound(t *testing.T) {
	c := newTestCoordinator()
	_, err := c.Status(context.Background(), "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent index")
	}
}

func TestCoordinator_Build(t *testing.T) {
	c := newTestCoordinator()
	report, err := c.Build(context.Background(), "pageindex", BuildScope{}, BuildOpts{Mode: BuildIncremental})
	if err != nil {
		t.Fatal(err)
	}
	if report.IndexName != "pageindex" {
		t.Errorf("IndexName = %q", report.IndexName)
	}
}

func TestCoordinator_Build_NotFound(t *testing.T) {
	c := newTestCoordinator()
	_, err := c.Build(context.Background(), "nonexistent", BuildScope{}, BuildOpts{})
	if err == nil {
		t.Error("expected error for nonexistent index")
	}
}

func TestCoordinator_Build_ConcurrentBlocked(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	reg := NewRegistry()

	// slowIndex takes time to build.
	slow := &slowBuildIndex{stubIndex: *newStubIndex("slow", "1.0"), buildDelay: 200 * time.Millisecond}
	reg.Register(slow)
	c := NewCoordinator(reg, logger)

	var wg sync.WaitGroup
	var err1, err2 error

	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err1 = c.Build(context.Background(), "slow", BuildScope{}, BuildOpts{})
	}()
	// Small delay to ensure first build starts.
	time.Sleep(20 * time.Millisecond)
	go func() {
		defer wg.Done()
		_, err2 = c.Build(context.Background(), "slow", BuildScope{}, BuildOpts{})
	}()
	wg.Wait()

	// One should succeed, one should get BuildInProgress.
	if err1 != nil && err2 != nil {
		t.Error("both builds failed")
	}
	if err1 == nil && err2 == nil {
		t.Error("both builds succeeded — concurrency not enforced")
	}
}

func TestCoordinator_Query(t *testing.T) {
	c := newTestCoordinator()
	result, err := c.Query(context.Background(), "pageindex", "test", QueryOpts{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Error("expected non-nil result")
	}
}

func TestCoordinator_Get(t *testing.T) {
	c := newTestCoordinator()
	item, err := c.Get(context.Background(), "pageindex", "item-1", GetOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != "item-1" {
		t.Errorf("ID = %q", item.ID)
	}
}

func TestCoordinator_Compact(t *testing.T) {
	c := newTestCoordinator()
	report, err := c.Compact(context.Background(), "pageindex")
	if err != nil {
		t.Fatal(err)
	}
	if report.IndexName != "pageindex" {
		t.Errorf("IndexName = %q", report.IndexName)
	}
}

func TestCoordinator_Compact_NotFound(t *testing.T) {
	c := newTestCoordinator()
	_, err := c.Compact(context.Background(), "nonexistent")
	if err == nil {
		t.Error("expected error")
	}
}

func TestCoordinator_Purge(t *testing.T) {
	c := newTestCoordinator()
	err := c.Purge(context.Background(), "pageindex")
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoordinator_Purge_NotFound(t *testing.T) {
	c := newTestCoordinator()
	err := c.Purge(context.Background(), "nonexistent")
	if err == nil {
		t.Error("expected error")
	}
}

func TestCoordinator_HandleFileChangeHints(t *testing.T) {
	c := newTestCoordinator()
	// Should not panic or error — just routes to interested indexes.
	c.HandleFileChangeHints(context.Background(), []string{"/src/main.go"}, "hook:PostToolUse")
}

func TestCoordinator_Shutdown(t *testing.T) {
	c := newTestCoordinator()
	if err := c.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// slowBuildIndex is a stub that takes time to build, for concurrency testing.
type slowBuildIndex struct {
	stubIndex
	buildDelay time.Duration
}

func (s *slowBuildIndex) Build(ctx context.Context, scope BuildScope, opts BuildOpts) (*BuildReport, error) {
	select {
	case <-time.After(s.buildDelay):
	case <-ctx.Done():
		return &BuildReport{IndexName: s.meta.Name, Interrupted: true}, ctx.Err()
	}
	return &BuildReport{IndexName: s.meta.Name, Mode: opts.Mode}, nil
}
