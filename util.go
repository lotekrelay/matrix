package matrix

import (
	"encoding/base64"
	"math"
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

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func clampInt(v, lo, hi int) int {
	return min(hi, max(lo, v))
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if hi < lo {
		hi = lo
	}
	return min(hi, max(lo, v))
}

func lerpF(a, b, t float64) float64 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return a + (b-a)*t
}

const (
	fnv32Offset uint32 = 2166136261
	fnv32Prime  uint32 = 16777619
	fnv64Offset uint64 = 14695981039346656037
	fnv64Prime  uint64 = 1099511628211
)

func fnv32Step(h, v uint32) uint32 {
	return (h ^ v) * fnv32Prime
}

func fnv64Mix(h, v uint64) uint64 {
	for range 8 {
		h ^= v & 0xFF
		h *= fnv64Prime
		v >>= 8
	}
	return h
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

type pixelCache[K comparable, V interface{ byteSize() int }] struct {
	m          map[K]V
	bytes      int
	maxEntries int
	maxBytes   int
}

func (c *pixelCache[K, V]) put(k K, v V) {
	if k != k {
		return
	}
	size := v.byteSize()
	if size > c.maxBytes/4 {
		return
	}
	if old, ok := c.m[k]; ok {
		c.bytes -= old.byteSize()
		delete(c.m, k)
	}
	for len(c.m) > 0 && (len(c.m) >= c.maxEntries || c.bytes+size > c.maxBytes) {
		n := 0
		for key, old := range c.m {
			if n&1 == 0 {
				c.bytes -= old.byteSize()
				delete(c.m, key)
			}
			n++
		}
	}
	c.m[k] = v
	c.bytes += size
}

type subEntry[F any] struct {
	id uint64
	fn F
}

// subList is an insertion-ordered, ID-keyed subscriber list synchronized externally by its owner.
type subList[F any] struct {
	seq     uint64
	entries []subEntry[F]
}

func (l *subList[F]) add(fn F) uint64 {
	l.seq++
	id := l.seq
	l.entries = append(l.entries, subEntry[F]{id: id, fn: fn})
	return id
}

func (l *subList[F]) remove(id uint64) bool {
	for i := range l.entries {
		if l.entries[i].id == id {
			l.entries = slices.Delete(l.entries, i, i+1)
			return true
		}
	}
	return false
}

func (l *subList[F]) len() int { return len(l.entries) }

func (l *subList[F]) snapshot(dst []F) []F {
	dst = dst[:0]
	for i := range l.entries {
		dst = append(dst, l.entries[i].fn)
	}
	return dst
}

func (l *subList[F]) clone() []F {
	if len(l.entries) == 0 {
		return nil
	}
	out := make([]F, len(l.entries))
	for i := range l.entries {
		out[i] = l.entries[i].fn
	}
	return out
}

func subscribeLocked[F any](mu *sync.Mutex, l *subList[F], fn F) Cleanup {
	mu.Lock()
	id := l.add(fn)
	mu.Unlock()
	return func() {
		mu.Lock()
		l.remove(id)
		mu.Unlock()
	}
}
