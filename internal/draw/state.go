// Package draw defines the internal state of a render call.
package draw

import "sync"

// State is shared by all Render functions that take part in a render call.
type State struct {
	// WantScene requests a scene in addition to SVG.
	WantScene bool

	// Icons and Math cache the results of the resolvers in Options.
	Icons Memo[string, string]
	Math  Memo[Formula, any]
}

// Formula is the cache key of a formula.
type Formula struct {
	TeX  string
	Size float64
}

// Memo caches the results of a function. It is safe for concurrent use.
// Concurrent calls for the same key can call the function more than once.
type Memo[K comparable, V any] struct {
	mu   sync.Mutex
	seen map[K]V
}

// Get returns the cached value for key, or calls ask and caches the result.
func (m *Memo[K, V]) Get(key K, ask func() V) V {
	m.mu.Lock()
	v, ok := m.seen[key]
	m.mu.Unlock()
	if ok {
		return v
	}
	v = ask()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = make(map[K]V)
	}
	m.seen[key] = v
	return v
}
