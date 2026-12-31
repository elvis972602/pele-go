package core

// Entry is a key-value pair of a Map.
type Entry[K comparable, V any] struct {
	Key   K
	Value V
}

// Map is a map that preserves insertion order. The zero value is an empty map
// ready to use. Reading from a nil Map is allowed.
type Map[K comparable, V any] struct {
	index   map[K]int
	entries []Entry[K, V]
}

// NewMap returns an empty Map.
func NewMap[K comparable, V any]() *Map[K, V] {
	return &Map[K, V]{}
}

// Get returns the value for key and whether it exists.
func (m *Map[K, V]) Get(key K) (V, bool) {
	if m == nil || m.index == nil {
		var zero V
		return zero, false
	}
	idx, ok := m.index[key]
	if !ok {
		var zero V
		return zero, false
	}
	return m.entries[idx].Value, true
}

// GetOrZero returns the value for key, or the zero value of V.
func (m *Map[K, V]) GetOrZero(key K) V {
	v, _ := m.Get(key)
	return v
}

// Has reports whether key is present.
func (m *Map[K, V]) Has(key K) bool {
	if m == nil || m.index == nil {
		return false
	}
	_, ok := m.index[key]
	return ok
}

// Set inserts or updates key while preserving insertion order.
func (m *Map[K, V]) Set(key K, value V) {
	if m.index == nil {
		m.index = make(map[K]int)
	}
	if idx, ok := m.index[key]; ok {
		m.entries[idx].Value = value
		return
	}
	m.index[key] = len(m.entries)
	m.entries = append(m.entries, Entry[K, V]{Key: key, Value: value})
}

// Delete removes key from the map.
func (m *Map[K, V]) Delete(key K) bool {
	if m == nil || m.index == nil {
		return false
	}
	idx, ok := m.index[key]
	if !ok {
		return false
	}
	delete(m.index, key)
	m.entries = append(m.entries[:idx], m.entries[idx+1:]...)
	for i := idx; i < len(m.entries); i++ {
		m.index[m.entries[i].Key] = i
	}
	return true
}

// Len returns the number of entries.
func (m *Map[K, V]) Len() int {
	if m == nil {
		return 0
	}
	return len(m.entries)
}

// Entries returns the entries in insertion order. The caller must not modify
// the returned slice.
func (m *Map[K, V]) Entries() []Entry[K, V] {
	if m == nil {
		return nil
	}
	return m.entries
}

// Clear empties the map.
func (m *Map[K, V]) Clear() {
	if m == nil {
		return
	}
	clear(m.index)
	m.entries = m.entries[:0]
}
