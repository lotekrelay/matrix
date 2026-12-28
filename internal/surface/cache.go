package surface

import (
	"cmp"
	"maps"
	"slices"
	"sync"
)

// cache keeps values that take long to make, up to a number of bytes. When it is full, those that have not been used
// for the longest time go, until half of it is free.
type cache[K comparable, V any] struct {
	limit int         // Most bytes that it holds.
	size  func(V) int // Bytes of a value.

	mu      sync.Mutex
	entries map[K]*entry[V]
	bytes   int
	clock   uint64 // Counts up with every use.
}

type entry[V any] struct {
	value V
	bytes int
	used  uint64 // The clock at its last use.
}

// get returns the value of k, which build makes if there is none. Other callers do not wait for that, so two of them
// may build the same value at once; both get the one that was there first.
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

// entrySize is what an entry counts for beside its pixels, so that the number of small ones is bounded as well.
const entrySize = 1 << 10

// touch returns the entry of k, marked as the last one used, or nil.
func (c *cache[K, V]) touch(k K) *entry[V] {
	c.clock++
	e := c.entries[k]
	if e != nil {
		e.used = c.clock
	}
	return e
}

// evict drops the entries that have not been used for the longest time, until no more than the given number of bytes is
// left.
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
