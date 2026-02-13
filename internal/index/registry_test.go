package index

import (
	"context"
	"testing"
)

// stubIndex is a minimal Index implementation for testing.
type stubIndex struct {
	meta IndexMeta
}

func newStubIndex(name, version string) *stubIndex {
	return &stubIndex{
		meta: IndexMeta{
			Name:         name,
			Version:      version,
			Capabilities: []string{"fts"},
			Inputs:       []string{"files"},
			StorageDir:   name,
		},
	}
}

func (s *stubIndex) IndexInfo() IndexMeta { return s.meta }

func (s *stubIndex) Build(_ context.Context, _ BuildScope, _ BuildOpts) (*BuildReport, error) {
	return &BuildReport{IndexName: s.meta.Name, Mode: BuildIncremental}, nil
}

func (s *stubIndex) Update(_ context.Context, _ Changeset, _ UpdateOpts) (*UpdateReport, error) {
	return &UpdateReport{IndexName: s.meta.Name}, nil
}

func (s *stubIndex) Query(_ context.Context, q string, _ QueryOpts) (*QueryResult, error) {
	return &QueryResult{Results: []QueryHit{}}, nil
}

func (s *stubIndex) Get(_ context.Context, id string, _ GetOpts) (*Item, error) {
	return &Item{ID: id, Content: "test", TotalChunks: 1}, nil
}

func (s *stubIndex) Status(_ context.Context) (*IndexHealth, error) {
	return &IndexHealth{
		Name:    s.meta.Name,
		Version: s.meta.Version,
		Status:  IndexReady,
	}, nil
}

func (s *stubIndex) Compact(_ context.Context) (*CompactReport, error) {
	return &CompactReport{IndexName: s.meta.Name}, nil
}

func (s *stubIndex) Purge(_ context.Context) error { return nil }

func TestRegistry_RegisterAndGet(t *testing.T) {
	r := NewRegistry()
	idx := newStubIndex("pageindex", "0.1.0")

	if err := r.Register(idx); err != nil {
		t.Fatal(err)
	}

	got, err := r.Get("pageindex")
	if err != nil {
		t.Fatal(err)
	}
	if got.IndexInfo().Name != "pageindex" {
		t.Errorf("name = %q", got.IndexInfo().Name)
	}
}

func TestRegistry_DuplicateRegister(t *testing.T) {
	r := NewRegistry()
	idx := newStubIndex("pageindex", "0.1.0")

	if err := r.Register(idx); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(idx); err == nil {
		t.Error("expected error for duplicate registration")
	}
}

func TestRegistry_GetNotFound(t *testing.T) {
	r := NewRegistry()
	_, err := r.Get("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent index")
	}
}

func TestRegistry_List(t *testing.T) {
	r := NewRegistry()
	r.Register(newStubIndex("pageindex", "0.1.0"))
	r.Register(newStubIndex("symbolindex", "0.1.0"))

	metas := r.List()
	if len(metas) != 2 {
		t.Errorf("List returned %d, want 2", len(metas))
	}
}

func TestRegistry_Unregister(t *testing.T) {
	r := NewRegistry()
	r.Register(newStubIndex("pageindex", "0.1.0"))

	if err := r.Unregister("pageindex"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get("pageindex"); err == nil {
		t.Error("expected error after unregister")
	}
}

func TestRegistry_UnregisterNotFound(t *testing.T) {
	r := NewRegistry()
	if err := r.Unregister("nonexistent"); err == nil {
		t.Error("expected error for unregistering nonexistent index")
	}
}

func TestRegistry_All(t *testing.T) {
	r := NewRegistry()
	r.Register(newStubIndex("a", "1.0"))
	r.Register(newStubIndex("b", "1.0"))

	all := r.All()
	if len(all) != 2 {
		t.Errorf("All returned %d, want 2", len(all))
	}
}

func TestIndexStatus_String(t *testing.T) {
	tests := []struct {
		status IndexStatus
		want   string
	}{
		{IndexEmpty, "empty"},
		{IndexBuilding, "building"},
		{IndexReady, "ready"},
		{IndexStale, "stale"},
		{IndexError, "error"},
		{IndexStatus(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.status.String(); got != tt.want {
			t.Errorf("IndexStatus(%d).String() = %q, want %q", tt.status, got, tt.want)
		}
	}
}
