package surface

import (
	"cmp"
	"maps"
	"slices"
	"sync"
)

// cache is a byte-bounded LRU cache. When full, it evicts the least recently
// used entries until at least half of limit is free.
type cache[K comparable, V any] struct {
	limit int         // Maximum total bytes retained.
	size  func(V) int // Returns the byte size of a cached value.

	mu      sync.Mutex
	entries map[K]*entry[V]
	bytes   int
	clock   uint64 // Monotonic access counter for LRU ordering.
}

type entry[V any] struct {
	value V
	bytes int
	used  uint64 // Value of cache.clock on last access.
}

// get returns the cached value for k, calling build outside the lock on a miss.
// Concurrent misses for the same key may run build more than once; the first
// stored value is returned to all callers.
func (c *cache[K, V]) get(k K, build func() V) V {
	c.mu.Lock()
	found := c.touch(k)
	c.mu.Unlock()
	if found != nil {
		return found.value
	}

	made := &entry[V]{value: build()}
	made.bytes = c.size(made.value) + entrySize
	c.mu.Lock()
	defer c.mu.Unlock()
	if found := c.touch(k); found != nil {
		return found.value
	}
	if made.bytes > c.limit {
		return made.value
	}
	if c.bytes+made.bytes > c.limit {
		c.evict(max(c.limit/2-made.bytes, 0))
	}
	if c.entries == nil {
		c.entries = make(map[K]*entry[V])
	}
	made.used = c.clock
	c.entries[k] = made
	c.bytes += made.bytes
	return made.value
}

// entrySize is the fixed per-entry overhead charged in addition to value bytes
// so small entries cannot accumulate without bound.
const entrySize = 1 << 10

// touch updates the access timestamp for k and returns its entry, or nil if absent.
// Caller must hold c.mu.
func (c *cache[K, V]) touch(k K) *entry[V] {
	c.clock++
	e := c.entries[k]
	if e != nil {
		e.used = c.clock
	}
	return e
}

// evict removes the least recently used entries until total bytes do not exceed left.
// Caller must hold c.mu.
func (c *cache[K, V]) evict(left int) {
	byAge := func(a, b K) int { return cmp.Compare(c.entries[a].used, c.entries[b].used) }
	for _, k := range slices.SortedFunc(maps.Keys(c.entries), byAge) {
		if c.bytes <= left {
			return
		}
		c.bytes -= c.entries[k].bytes
		delete(c.entries, k)
	}
}
