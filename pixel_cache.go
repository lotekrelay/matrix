package matrix

import (
	"cmp"
	"encoding/base64"
	"maps"
	"slices"
	"sync"
)

const (
	defaultCellW = 10
	defaultCellH = 20
)

func cellPixels(caps Capabilities) (int, int) {
	cw, ch := caps.CellWidthPx, caps.CellHeightPx
	if cw <= 0 {
		cw = defaultCellW
	}
	if ch <= 0 {
		ch = defaultCellH
	}
	return cw, ch
}

func nextPlacementID(id uint32) uint32 {
	return sanitizePlacementID(id*1664525 + 1013904223)
}

func appendBase64(dst, src []byte) []byte {
	n := base64.StdEncoding.EncodedLen(len(src))
	dst = slices.Grow(dst, n)
	base64.StdEncoding.Encode(dst[len(dst):len(dst)+n], src)
	return dst[:len(dst)+n]
}

// pixelCache keeps what is costly to compute from pixels, up to maxEntries values of
// maxBytes in total. Full, it drops the least recently used until it is half empty.
type pixelCache[K comparable, V interface{ byteSize() int }] struct {
	maxEntries, maxBytes int

	mu    sync.Mutex
	m     map[K]*cachedValue[K, V]
	bytes int
	clock uint64
}

type cachedValue[K comparable, V any] struct {
	k    K
	v    V
	used uint64
}

// getOrBuild returns the value of k, which build makes if the cache does not hold it.
func (c *pixelCache[K, V]) getOrBuild(k K, build func() V) V {
	c.mu.Lock()
	e := c.touch(k)
	c.mu.Unlock()
	if e != nil {
		return e.v
	}
	v := build()
	size := v.byteSize()
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.touch(k); e != nil {
		return e.v
	}
	if size > c.maxBytes || k != k {
		return v
	}
	if len(c.m) >= c.maxEntries || c.bytes+size > c.maxBytes {
		byAge := func(a, b *cachedValue[K, V]) int { return cmp.Compare(a.used, b.used) }
		for _, old := range slices.SortedFunc(maps.Values(c.m), byAge) {
			if len(c.m) < c.maxEntries/2 && c.bytes+size <= c.maxBytes/2 {
				break
			}
			c.bytes -= old.v.byteSize()
			delete(c.m, old.k)
		}
	}
	if c.m == nil {
		c.m = make(map[K]*cachedValue[K, V])
	}
	c.m[k] = &cachedValue[K, V]{k: k, v: v, used: c.clock}
	c.bytes += size
	return v
}

// touch returns the entry of k, marked as the last one used, or nil.
func (c *pixelCache[K, V]) touch(k K) *cachedValue[K, V] {
	c.clock++
	e := c.m[k]
	if e != nil {
		e.used = c.clock
	}
	return e
}
