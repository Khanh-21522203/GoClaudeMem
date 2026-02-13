package index

import (
	"fmt"
	"sync"
)

// Registry is a typed map of registered index implementations.
// It is immutable after engine Init — no dynamic registration during a session.
type Registry struct {
	mu      sync.RWMutex
	indexes map[string]Index
}

// NewRegistry creates an empty index registry.
func NewRegistry() *Registry {
	return &Registry{
		indexes: make(map[string]Index),
	}
}

// Register adds an index to the registry. Names must be unique.
func (r *Registry) Register(idx Index) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	meta := idx.IndexInfo()
	if _, exists := r.indexes[meta.Name]; exists {
		return fmt.Errorf("index already registered: %s", meta.Name)
	}
	r.indexes[meta.Name] = idx
	return nil
}

// Get returns the index with the given name, or an error if not found.
func (r *Registry) Get(name string) (Index, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	idx, ok := r.indexes[name]
	if !ok {
		return nil, fmt.Errorf("index not registered: %s", name)
	}
	return idx, nil
}

// List returns metadata for all registered indexes.
func (r *Registry) List() []IndexMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()

	metas := make([]IndexMeta, 0, len(r.indexes))
	for _, idx := range r.indexes {
		metas = append(metas, idx.IndexInfo())
	}
	return metas
}

// Unregister removes an index from the registry.
func (r *Registry) Unregister(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.indexes[name]; !ok {
		return fmt.Errorf("index not registered: %s", name)
	}
	delete(r.indexes, name)
	return nil
}

// All returns all registered indexes.
func (r *Registry) All() []Index {
	r.mu.RLock()
	defer r.mu.RUnlock()

	all := make([]Index, 0, len(r.indexes))
	for _, idx := range r.indexes {
		all = append(all, idx)
	}
	return all
}
